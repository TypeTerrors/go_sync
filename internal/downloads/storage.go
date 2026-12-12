package downloads

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

// A payload maps a contiguous sequence of GoSync chunks onto one file or a
// file tree. Stage and destination live on the same filesystem. Each call
// opens files under os.Root, including reads after a user moves a download.
type payload struct {
	folder, base, proofs string
	files                []dm.File
	offsets              []int64
}

func newPayload(folder, base, proofs string, files []dm.File) *payload {
	p := &payload{folder: folder, base: base, proofs: proofs, files: files}
	var offset int64
	for _, f := range files {
		p.offsets = append(p.offsets, offset)
		offset += f.Size
	}
	return p
}

func (p *payload) name(i int) string {
	if len(p.files) == 0 {
		return p.base
	}
	return filepath.Join(p.base, filepath.FromSlash(p.files[i].Name))
}

func (p *payload) prepare() error {
	if err := os.MkdirAll(p.folder, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(p.folder)
	if err != nil {
		return err
	}
	defer root.Close()
	if len(p.files) > 0 {
		if err := root.Mkdir(p.base, 0700); err != nil {
			if !errors.Is(err, os.ErrExist) {
				return err
			}
			info, err := root.Lstat(p.base)
			if err != nil || !info.IsDir() {
				return errors.New("invalid staging directory")
			}
		}
	}
	for i := 0; i < max(1, len(p.files)); i++ {
		path := p.name(i)
		if len(p.files) > 0 {
			if err = root.MkdirAll(filepath.Dir(path), 0700); err != nil {
				return err
			}
		}
		f, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if errors.Is(err, os.ErrExist) {
			st, err := root.Lstat(path)
			if err != nil || !st.Mode().IsRegular() {
				return fmt.Errorf("invalid partial file %q", path)
			}
			continue
		}
		if err != nil {
			return err
		}
		if err = f.Close(); err != nil {
			return err
		}
	}
	return nil
}

// visit handles chunks crossing file boundaries, including empty files.
func (p *payload) visit(offset int64, length int, fn func(*os.Root, string, int64, int) error) error {
	if offset < 0 || offset > maxBytes-int64(length) {
		return errors.New("invalid chunk offset")
	}
	root, err := os.OpenRoot(p.folder)
	if err != nil {
		return err
	}
	defer root.Close()
	if len(p.files) == 0 {
		return fn(root, p.base, offset, length)
	}
	// Confine links inside a multi-file job to its own tree, even if
	// someone has replaced a directory since the original metadata check.
	tree, err := root.OpenRoot(p.base)
	if err != nil {
		return err
	}
	defer tree.Close()
	i := sort.Search(len(p.files), func(i int) bool { return p.offsets[i]+p.files[i].Size > offset })
	for length > 0 && i < len(p.files) {
		local := offset - p.offsets[i]
		n := min(int64(length), p.files[i].Size-local)
		if n > 0 {
			if err := fn(tree, filepath.FromSlash(p.files[i].Name), local, int(n)); err != nil {
				return err
			}
			offset += n
			length -= int(n)
		}
		i++
	}
	if length != 0 {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (p *payload) readAt(b []byte, offset int64) error {
	return p.visit(offset, len(b), func(root *os.Root, name string, pos int64, n int) error {
		f, err := root.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = f.ReadAt(b[:n], pos)
		b = b[n:]
		return err
	})
}

func (p *payload) writeAt(b []byte, offset int64, durable bool) error {
	return p.visit(offset, len(b), func(root *os.Root, name string, pos int64, n int) error {
		f, err := root.OpenFile(name, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		if _, err = f.WriteAt(b[:n], pos); err != nil {
			return err
		}
		b = b[n:]
		if durable {
			return f.Sync()
		}
		return nil
	})
}

func (p *payload) syncRange(offset int64, length int) error {
	return p.visit(offset, length, func(root *os.Root, name string, _ int64, _ int) error {
		f, err := root.OpenFile(name, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		return f.Sync()
	})
}

const proofSize = sha256.Size + ed25519.SignatureSize

func (p *payload) writeProof(index int, digest, signature []byte) error {
	f, err := os.OpenFile(p.proofs, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	var proof [proofSize]byte
	copy(proof[:], digest)
	copy(proof[sha256.Size:], signature)
	if _, err = f.WriteAt(proof[:], int64(index)*proofSize); err != nil {
		return err
	}
	return f.Sync()
}

// Never serve a changed file under a previously advertised digest.
func (p *payload) checked(h manifest, index int, b []byte) ([]byte, error) {
	length := h.chunkLength(index)
	if length == 0 || len(b) != length {
		return nil, errors.New("invalid chunk size")
	}
	var proof [proofSize]byte
	f, err := os.Open(p.proofs)
	if err != nil {
		return nil, err
	}
	_, err = f.ReadAt(proof[:], int64(index)*proofSize)
	f.Close()
	if err != nil {
		return nil, err
	}
	if err = p.readAt(b, int64(index)*dm.ChunkSize); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	signature := proof[sha256.Size:]
	if !bytes.Equal(proof[:sha256.Size], sum[:]) || !ed25519.Verify(h.Key, proofMessage(h.Generation, index, length, sum[:]), signature) {
		return nil, errors.New("chunk failed integrity check")
	}
	return signature, nil
}

func (p *payload) digest(ctx context.Context, h manifest) ([]byte, error) {
	root, err := os.OpenRoot(p.folder)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if len(p.files) > 0 {
		// A directory rename publishes all its entries. Reject surprises
		// (including symlinks or unrelated files added to the hidden stage).
		count := 0
		err := fs.WalkDir(root.FS(), p.base, func(_ string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				if !d.Type().IsRegular() {
					return errors.New("unexpected entry in download directory")
				}
				count++
			}
			return ctx.Err()
		})
		if err != nil {
			return nil, err
		}
		if count != len(p.files) {
			return nil, errors.New("unexpected file count in download directory")
		}
	}
	for i := 0; i < max(1, len(p.files)); i++ {
		size := h.Total
		if len(p.files) > 0 {
			size = p.files[i].Size
		}
		info, err := root.Lstat(p.name(i))
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() != size {
			return nil, fmt.Errorf("unexpected length for %s", p.name(i))
		}
	}
	// Revalidate the bytes against the original sealed ranges before
	// signing the final digest, including after a crash during publication.
	sum := sha256.New()
	buf := make([]byte, dm.ChunkSize)
	for i := 0; h.chunkLength(i) > 0; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		b := buf[:h.chunkLength(i)]
		if _, err := p.checked(h, i, b); err != nil {
			return nil, fmt.Errorf("verify chunk %d: %w", i, err)
		}
		sum.Write(b)
	}
	return sum.Sum(nil), nil
}
