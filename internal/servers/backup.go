package servers

import (
	"archive/tar"
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/TypeTerrors/go_sync/internal/pathguard"
	"github.com/TypeTerrors/go_sync/internal/publish"
	pb "github.com/TypeTerrors/go_sync/proto"
)

// Backup captures a stopped replica's current tracked files. State, credentials,
// tombstones and local retained versions are deliberately outside the archive.
// With recipients, the tar stream flows directly into age and only encrypted
// bytes reach the output file. In both cases the digest covers stored bytes.
func (e *Engine) Backup(output string, recipients ...age.Recipient) (string, error) {
	if !e.skipInitialScan {
		return "", errors.New("backup requires a stopped workspace")
	}
	if len(recipients) == 0 && strings.EqualFold(filepath.Ext(output), ".age") {
		return "", errors.New("use --age-recipients with an .age archive")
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
	outputDir, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer outputDir.Close()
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
	tmp := ".gosync-backup-" + rand.Text()
	f, err := outputDir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	defer outputDir.Remove(tmp)
	defer f.Close()
	sum := sha256.New()
	dst := io.MultiWriter(f, sum)
	var encrypted io.WriteCloser
	if len(recipients) > 0 {
		encrypted, err = age.Encrypt(dst, recipients...)
		if err != nil {
			return "", fmt.Errorf("encrypt backup: %w", err)
		}
		dst = encrypted
	}
	tw := tar.NewWriter(dst)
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
	if encrypted != nil {
		if err := encrypted.Close(); err != nil {
			return "", fmt.Errorf("finish encrypted backup: %w", err)
		}
	}
	if err := f.Sync(); err != nil {
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if err := outputDir.Link(tmp, filepath.Base(output)); err != nil {
		return "", err
	}
	d, err := outputDir.Open(".")
	if err != nil {
		return "", err
	}
	defer d.Close()
	if err := publish.Sync(d); err != nil {
		return "", fmt.Errorf("archive written but directory sync failed: %w", err)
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

// CheckBackup verifies stored bytes without access to a decryption key.
// This checks storage integrity and cannot replace a recovery drill.
func CheckBackup(archive, digest string) error {
	f, err := verifiedArchive(archive, digest)
	if err != nil {
		return err
	}
	return f.Close()
}

func verifiedArchive(archive, digest string) (*os.File, error) {
	if raw, err := hex.DecodeString(digest); err != nil || len(raw) != sha256.Size {
		return nil, errors.New("provide the trusted 64-digit SHA-256 printed by gosync backup")
	}
	// Avoid blocking on named pipes. Check again after opening the file.
	info, err := os.Stat(archive)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected a regular archive file")
	}
	f, err := os.Open(archive)
	if err != nil {
		return nil, err
	}
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		f.Close()
		return nil, errors.New("archive changed while opening")
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		f.Close()
		return nil, err
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), digest) {
		f.Close()
		return nil, errors.New("archive SHA-256 mismatch")
	}
	return f, nil
}

// Recover works on an entirely new machine without the original peer identity
// or database. The digest must come from a trusted record kept with each backup.
func Recover(archive, digest, output string, identities ...age.Identity) error {
	if len(identities) == 0 && strings.EqualFold(filepath.Ext(archive), ".age") {
		return errors.New("use --age-identity to recover an encrypted archive")
	}
	f, err := verifiedArchive(archive, digest)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	hash := sha256.New()
	stream := io.TeeReader(f, hash)
	if len(identities) > 0 {
		stream, err = age.Decrypt(stream, identities...)
		if err != nil {
			return fmt.Errorf("decrypt backup: %w", err)
		}
	}
	// A stopped recovery may leave a private staging directory. Publish
	// only after validating every entry and both digests, with no overwrite.
	output = filepath.Clean(output)
	name := filepath.Base(output)
	parent, err := os.OpenRoot(filepath.Dir(output))
	if err != nil {
		return err
	}
	defer parent.Close()
	if _, err := parent.Lstat(name); !os.IsNotExist(err) {
		if err == nil {
			err = os.ErrExist
		}
		return fmt.Errorf("choose a new recovery directory: %w", err)
	}
	tmp := ".gosync-local-recover-" + rand.Text()
	if err := parent.Mkdir(tmp, 0700); err != nil {
		return err
	}
	complete := false
	defer func() {
		if !complete {
			parent.RemoveAll(tmp)
		}
	}()
	if err := extractBackup(parent, tmp, stream); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), digest) {
		return errors.New("archive changed during recovery")
	}
	dir, err := parent.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := publish.Rename(dir, tmp, dir, name); err != nil {
		return fmt.Errorf("choose a new recovery directory: %w", err)
	}
	complete = true
	return publish.Sync(dir)
}

func extractBackup(parent *os.Root, stage string, stream io.Reader) error {
	root, err := parent.OpenRoot(stage)
	if err != nil {
		return err
	}
	defer root.Close()
	// Even an empty archive emitted by tar.Writer has two end blocks.
	data := bufio.NewReader(stream)
	if _, err := data.Peek(1024); err != nil {
		return fmt.Errorf("incomplete backup: %w", err)
	}
	tr := tar.NewReader(data)
	names := make(map[string]bool)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		key := foldedPath(strings.TrimSuffix(h.Name, "/"))
		if names[key] {
			return fmt.Errorf("duplicate or ambiguous backup entry %q", h.Name)
		}
		names[key] = true
		if err := recoverEntry(root, h, tr); err != nil {
			return fmt.Errorf("recover %q: %w", h.Name, err)
		}
	}
	// Read through age's final authentication tag even after the tar end
	// marker. The second digest catches changes during extraction.
	if _, err := io.Copy(io.Discard, data); err != nil {
		return err
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	return publish.Sync(dir)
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
