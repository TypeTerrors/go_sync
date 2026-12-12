package servers

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TypeTerrors/go_sync/internal/pathguard"
	pb "github.com/TypeTerrors/go_sync/proto"
)

// Backup captures a stopped replica's current tracked files. State, credentials,
// tombstones and local retained versions are deliberately outside the archive.
func (e *Engine) Backup(output string) (string, error) {
	if !e.skipInitialScan {
		return "", errors.New("backup requires a stopped workspace")
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(output))
	if err != nil {
		return "", err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for _, base := range []string{e.root.Name(), e.stateDir} {
		inside, err := pathguard.Within(base, dir)
		if err != nil {
			return "", err
		}
		if inside {
			return "", errors.New("choose a backup location outside the shared folder and private state")
		}
	}
	if issues, err := e.Verify(); err != nil {
		return "", err
	} else if len(issues) > 0 {
		return "", fmt.Errorf("workspace differs from saved revisions at %q, run gosync verify before backup", issues[0].Path)
	}
	entries := e.StoredManifest().Files
	e.mu.Lock()
	defer e.mu.Unlock()
	// Publish only a closed, complete archive, without replacing a previous
	// backup even if a second job picked the same filename.
	f, err := os.CreateTemp(dir, ".gosync-backup-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	sum := sha256.New()
	tw := tar.NewWriter(io.MultiWriter(f, sum))
	for _, entry := range entries {
		if entry.IsDeleted || e.ignoredLocked(entry.FileName, entry.IsDirectory) {
			continue
		}
		if err := e.archiveEntry(tw, entry); err != nil {
			return "", fmt.Errorf("archive %q: %w", entry.FileName, err)
		}
	}
	if err := tw.Close(); err != nil {
		return "", err
	}
	if err := f.Sync(); err != nil {
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if err := os.Link(f.Name(), filepath.Join(dir, filepath.Base(output))); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

func (e *Engine) archiveEntry(tw *tar.Writer, entry *pb.FileEntry) error {
	if err := validName(entry.FileName); err != nil {
		return err
	}
	h := &tar.Header{Name: entry.FileName, Typeflag: tar.TypeReg, Mode: int64(entry.Mode) & 0777,
		Size: entry.FileSize, ModTime: time.UnixMilli(entry.ModifiedMillis), Format: tar.FormatPAX}
	if entry.IsDirectory {
		h.Typeflag = tar.TypeDir
		h.Name += "/"
		return tw.WriteHeader(h)
	}
	f, err := e.root.Open(entry.FileName)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := tw.WriteHeader(h); err != nil {
		return err
	}
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tw, hash), f); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != entry.Hash {
		return errors.New("content changed during backup")
	}
	return nil
}

// Recover works on an entirely new machine without the original peer identity
// or database. The digest must come from a trusted record kept with each backup.
func Recover(archive, digest, output string) error {
	if raw, err := hex.DecodeString(digest); err != nil || len(raw) != sha256.Size {
		return errors.New("provide the trusted 64-digit SHA-256 printed by gosync backup")
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return errors.New("recovery requires a regular archive file")
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), digest) {
		return errors.New("archive SHA-256 mismatch")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := os.Mkdir(output, 0700); err != nil {
		return fmt.Errorf("choose a new recovery directory: %w", err)
	}
	complete := false
	defer func() {
		if !complete {
			os.RemoveAll(output)
		}
	}()
	root, err := os.OpenRoot(output)
	if err != nil {
		return err
	}
	defer root.Close()
	hash.Reset()
	stream := io.TeeReader(f, hash)
	tr := tar.NewReader(stream)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if err := recoverEntry(root, h, tr); err != nil {
			return fmt.Errorf("recover %q: %w", h.Name, err)
		}
	}
	// Include any bytes after the end marker and catch changes during extraction.
	if _, err := io.Copy(io.Discard, stream); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), digest) {
		return errors.New("archive changed during recovery")
	}
	complete = true
	return nil
}

func recoverEntry(root *os.Root, h *tar.Header, data io.Reader) error {
	name := strings.TrimSuffix(h.Name, "/")
	if err := validName(name); err != nil {
		return err
	}
	switch h.Typeflag {
	case tar.TypeDir:
		return root.Mkdir(name, 0755)
	case tar.TypeReg:
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		defer f.Close()
		if _, err = io.Copy(f, data); err != nil {
			return err
		}
		if err := f.Chmod(os.FileMode(h.Mode) & 0777); err != nil {
			return err
		}
		if err := f.Sync(); err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		return root.Chtimes(name, h.ModTime, h.ModTime)
	default:
		return errors.New("unsupported backup entry")
	}
}
