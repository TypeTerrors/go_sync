package downloads

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/servers"
	"golang.org/x/text/unicode/norm"
)

func httpName(u *url.URL, disposition string) string {
	_, params, _ := mime.ParseMediaType(disposition)
	for _, candidate := range []string{params["filename"], path.Base(u.Path)} {
		name := norm.NFC.String(strings.TrimSpace(candidate))
		if servers.PortableName(name) == nil {
			return name
		}
	}
	return "download"
}

func (j *job) prefix() int64 {
	var n int64
	for i := 0; j.local.Verified.Has(i); i++ {
		n += int64(j.rec.Header.chunkLength(i))
	}
	return n
}

func (j *job) copyFile(ctx context.Context) error {
	f, err := os.Open(j.rec.Source)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return errors.New("source is no longer a regular file")
	}
	stamp := fmt.Sprintf("%d:%d", st.Size(), st.ModTime().UnixNano())
	offset := int64(0)
	h := j.rec.Header
	if len(j.rec.Signature) > 0 {
		if j.rec.Validator == stamp {
			offset = j.prefix()
		} else {
			h.Generation++
		}
	}
	h.Total = st.Size()
	h.Name = norm.NFC.String(filepath.Base(j.rec.Source))
	h.Digest = nil
	if err = j.prepare(h, nil, stamp); err != nil {
		return err
	}
	if _, err = f.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	if err = j.ingest(ctx, f, offset); err != nil {
		return err
	}
	after, err := f.Stat()
	if err != nil {
		return err
	}
	if after.Size() != st.Size() || !after.ModTime().Equal(st.ModTime()) {
		return errors.New("source changed during transfer, retry to start a new version")
	}
	return nil
}

func validator(resp *http.Response) string {
	if tag := resp.Header.Get("ETag"); strings.HasPrefix(tag, "\"") {
		return tag
	}
	return resp.Header.Get("Last-Modified")
}

func downloadRequest(ctx context.Context, source, tag string, offset int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, errors.New("invalid download URL")
	}
	req.Header.Set("Accept-Encoding", "identity")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		req.Header.Set("If-Range", tag)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// URL errors can contain signed query strings.
		var target *url.Error
		if errors.As(err, &target) {
			return nil, target.Err
		}
		return nil, err
	}
	return resp, nil
}

func (j *job) http(ctx context.Context) error {
	h := j.rec.Header
	tag := j.rec.Validator
	offset := int64(0)
	if tag != "" && h.Total > 0 {
		offset = j.prefix()
	}
	if offset == h.Total && h.Total > 0 {
		return nil
	}
	// Bound idle time, while allowing arbitrarily long active transfers.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(90*time.Second, cancel)
	defer timer.Stop()
	resp, err := downloadRequest(ctx, j.rec.Source, tag, offset)
	if err != nil {
		return err
	}
	if offset > 0 && resp.StatusCode != http.StatusOK {
		expected := fmt.Sprintf("bytes %d-%d/%d", offset, h.Total-1, h.Total)
		if resp.StatusCode != http.StatusPartialContent || validator(resp) != tag || resp.Header.Get("Content-Range") != expected || resp.ContentLength != h.Total-offset {
			resp.Body.Close()
			resp, err = downloadRequest(ctx, j.rec.Source, "", 0)
			if err != nil {
				return err
			}
			offset = 0
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		if len(j.rec.Signature) > 0 {
			h.Generation++
		}
		offset = 0
		h.Total = resp.ContentLength
		h.Name = httpName(resp.Request.URL, resp.Header.Get("Content-Disposition"))
		h.Digest = nil
	} else if resp.StatusCode != http.StatusPartialContent || offset == 0 {
		return fmt.Errorf("HTTP %s", resp.Status)
	}
	if err = j.prepare(h, nil, validator(resp)); err != nil {
		return err
	}
	return j.ingest(ctx, idleReader{resp.Body, timer}, offset)
}

type idleReader struct {
	io.Reader
	timer *time.Timer
}

func (r idleReader) Read(b []byte) (int, error) {
	n, err := r.Reader.Read(b)
	if n > 0 {
		r.timer.Reset(90 * time.Second)
	}
	return n, err
}

func (j *job) ingest(ctx context.Context, src io.Reader, offset int64) error {
	buf := make([]byte, dm.ChunkSize)
	total := j.rec.Header.Total
	for offset != total {
		if err := ctx.Err(); err != nil {
			return err
		}
		index := int(offset / dm.ChunkSize)
		j.markReceiving(index)
		n, err := io.ReadFull(src, buf)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			if total >= 0 && offset+int64(n) != total {
				return io.ErrUnexpectedEOF
			}
			if total < 0 {
				total = offset + int64(n)
				if err := j.setLength(total); err != nil {
					return err
				}
			}
			if n == 0 {
				break
			}
		} else if err != nil {
			return err
		}
		if err := j.seal(index, buf[:n], nil, false); err != nil {
			return err
		}
		offset += int64(n)
	}
	j.markReceiving(-1)
	return nil
}

func (j *job) setLength(total int64) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.rec.Header.Total = total
	data, err := j.rec.Header.encode()
	if err != nil {
		return err
	}
	j.rec.Signature = ed25519.Sign(j.rec.Key, data)
	return j.saveLocked()
}
