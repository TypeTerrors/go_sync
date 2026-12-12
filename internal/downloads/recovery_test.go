package downloads

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

func failed(j dm.Job) bool { return j.State == dm.Failed }

func TestFocusedSnapshot(t *testing.T) {
	cfg := testConfig(t)
	m := &Manager{cfg: cfg, jobs: map[string]*job{}}
	for i, key := range []string{"one", "two", "three"} {
		r := record{State: dm.Paused, Header: manifest{Key: []byte(key), Files: []dm.File{{Name: key}}}}
		j := m.newJob(r)
		j.local.Verified.Set(i)
		j.local.Bytes = dm.ChunkSize
		m.jobs[j.id] = j
	}
	for _, focus := range []string{"", fingerprint([]byte("three"))} {
		s := m.DownloadView(focus)
		details := 0
		for _, j := range s.Jobs {
			p := j.Device(s.Device.ID)
			if p.Bytes != dm.ChunkSize {
				t.Fatal("missing local total")
			}
			if j.Summary {
				if len(j.Files)+len(p.Verified) != 0 {
					t.Fatal("summary included file or chunk details")
				}
				continue
			}
			details++
			if focus != "" && focus != j.ID || len(j.Files) != 1 || p.Verified.Count(0, 3) != 1 {
				t.Fatal("wrong focus or missing detail")
			}
		}
		if len(s.Jobs) != 3 || details != 1 {
			t.Fatal("expected one detail and two summaries")
		}
	}
}

func TestManifestUpdatesPreserveLayout(t *testing.T) {
	h := manifest{Origin: strings.Repeat("1", 32), Name: "original", Generation: 1, Kind: "HTTP", Total: -1}
	j := &job{rec: record{Header: h}}
	final := h
	final.Total = 10
	final.Digest = make([]byte, sha256.Size)
	for _, change := range []func(*manifest){
		func(n *manifest) { n.Name = "renamed" },
		func(n *manifest) { n.Origin = strings.Repeat("2", 32) },
		func(n *manifest) { n.Targets = []string{strings.Repeat("3", 32)} },
		func(n *manifest) { n.Files = []dm.File{{Name: "file", Size: 10}} },
		func(n *manifest) { n.Kind = "File" },
	} {
		altered := final
		change(&altered)
		j.updateHeader(altered, nil)
		if j.next != nil {
			t.Fatalf("accepted incompatible update: %+v", altered)
		}
	}
	j.updateHeader(final, nil)
	if j.next == nil || j.next.header.Total != final.Total {
		t.Fatal("rejected final digest for the original download")
	}
}

func TestStageChangeDetectedAndRepaired(t *testing.T) {
	cfg := testConfig(t)
	data := bytes.Repeat([]byte("abcd"), dm.ChunkSize)
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			t.Error("resumed past a corrupt prefix")
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		w.Header().Set("ETag", `"tag"`)
		if requests.Add(1) == 1 {
			w.Write(data[:dm.ChunkSize])
			w.(http.Flusher).Flush()
			select {
			case <-gate:
			case <-r.Context().Done():
				return
			}
			w.Write(data[dm.ChunkSize:])
		} else {
			w.Write(data)
		}
	}))
	defer srv.Close()
	defer release()
	m := openTest(t, cfg)
	id := addTest(t, m, srv.URL+"/sample")
	waitJob(t, m, id, func(j dm.Job) bool { return j.Device(cfg.Device.ID).Bytes == dm.ChunkSize })
	j := m.lookup(id)
	j.mu.Lock()
	stage := j.payload
	j.mu.Unlock()
	if err := stage.writeAt([]byte{255}, 500, true); err != nil {
		t.Fatal(err)
	}
	release()
	bad := waitJob(t, m, id, failed)
	if !strings.Contains(bad.Error, "verify chunk") || bad.Digest != "" {
		t.Fatalf("signed a modified stage: %+v", bad)
	}
	if _, err := os.Stat(filepath.Join(cfg.Folder, "sample")); !os.IsNotExist(err) {
		t.Fatal("unverified file published")
	}
	if _, err := m.Action(t.Context(), dm.Request{Action: "resume", ID: id}); err != nil {
		t.Fatal(err)
	}
	checkFile(t, waitJob(t, m, id, finished).Path, data)
}

func TestStorageUnavailableThenRetry(t *testing.T) {
	cfg := testConfig(t)
	if err := os.WriteFile(cfg.Folder, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "report.txt")
	data := []byte("save once the destination is usable")
	if err := os.WriteFile(src, data, 0600); err != nil {
		t.Fatal(err)
	}
	m := openTest(t, cfg)
	id := addTest(t, m, src)
	if j := waitJob(t, m, id, func(j dm.Job) bool { return j.State == dm.NeedsFolder }); j.Error == "" {
		t.Fatal("missing failure reason")
	}
	checkFile(t, cfg.Folder, []byte("preserve"))
	if err := os.Rename(cfg.Folder, cfg.Folder+".old"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Action(t.Context(), dm.Request{Action: "resume", ID: id}); err != nil {
		t.Fatal(err)
	}
	checkFile(t, waitJob(t, m, id, finished).Path, data)
}

func TestProofCannotMoveAcrossChunksOrGenerations(t *testing.T) {
	m := openTest(t, testConfig(t))
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	h := manifest{Key: pub, Origin: strings.Repeat("1", 32), Name: "data", Kind: "File", Total: 2 * dm.ChunkSize, Generation: 2}
	b, err := h.encode()
	if err != nil {
		t.Fatal(err)
	}
	sig := ed25519.Sign(key, b)
	j := m.newJob(record{Header: h, Signature: sig, Folder: m.cfg.Folder})
	if err := j.prepare(h, sig, ""); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, dm.ChunkSize)
	sum := sha256.Sum256(data)
	for _, bad := range [][]byte{proofMessage(1, 0, len(data), sum[:]), proofMessage(2, 1, len(data), sum[:]), proofMessage(2, 0, len(data)-1, sum[:])} {
		if !errors.Is(j.seal(0, data, ed25519.Sign(key, bad), false), errBadChunk) {
			t.Error("accepted invalid proof")
		}
	}
	if j.local.Bytes != 0 {
		t.Fatal("announced an unverified range")
	}
	valid := ed25519.Sign(key, proofMessage(2, 0, len(data), sum[:]))
	if err = j.seal(0, data, valid, false); err != nil {
		t.Fatal(err)
	}
	if _, err = decodeManifest(j.id, append(b, ' '), sig); err == nil {
		t.Fatal("accepted modified manifest")
	}
}
