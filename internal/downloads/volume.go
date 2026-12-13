package downloads

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"github.com/TypeTerrors/go_sync/internal/publish"
)

type diskID struct {
	Device uint64
	Inode  uint64
}

type location struct {
	Folder string
	Volume diskID
	Label  string
	// ID is empty for the default inbox and for receiver-local choices.
	ID       string `json:",omitempty"`
	Revision uint64 `json:",omitempty"`
}

var errFolder = errors.New("needs folder")

func folderError(err error) error {
	if err == nil || errors.Is(err, errFolder) {
		return err
	}
	return fmt.Errorf("%w: %w", errFolder, err)
}

func storageError(err error) bool {
	return errors.Is(err, errFolder) || errors.Is(err, syscall.ENOSPC) ||
		errors.Is(err, syscall.EROFS) || errors.Is(err, syscall.EDQUOT) ||
		errors.Is(err, syscall.ENODEV) || errors.Is(err, syscall.EIO)
}

// Reject traversal before cleaning, including for a not-yet-created suffix.
// macOS supplies system aliases (/var, /tmp) in os.TempDir and file dialogs.
func folderSpelling(folder, goos string) (string, error) {
	if !filepath.IsAbs(folder) || slices.Contains(strings.Split(filepath.ToSlash(folder), "/"), "..") {
		return "", errors.New("choose an absolute folder without parent traversal")
	}
	folder = filepath.Clean(folder)
	for _, part := range strings.Split(filepath.ToSlash(folder), "/") {
		if strings.HasPrefix(strings.ToLower(part), ".gosync-local-") {
			return "", errors.New("select a folder outside partial downloads")
		}
	}
	if goos == "darwin" {
		for _, alias := range []string{"/tmp", "/var"} {
			if folder == alias || strings.HasPrefix(folder, alias+"/") {
				folder = "/private" + folder
				break
			}
		}
	}
	return folder, nil
}

// Compare without following links or requiring a disconnected drive to be
// present. The pin is still checked by bind before any use of that folder.
func sameInbox(a, b string) bool {
	if a == b {
		return true
	}
	x, err := folderSpelling(a, runtime.GOOS)
	y, otherErr := folderSpelling(b, runtime.GOOS)
	return err == nil && otherErr == nil && x == y
}

func cleanLocation(folder string) (string, error) {
	folder, err := folderSpelling(folder, runtime.GOOS)
	if err != nil {
		return "", err
	}
	real, err := canonical(folder)
	if err != nil {
		return "", err
	}
	if folder != real {
		return "", errors.New("choose the real folder instead of a symbolic link")
	}
	if filepath.Dir(folder) == folder || slices.Contains([]string{"/tmp", "/private/tmp", "/var", "/private/var", "/mnt", "/media", "/Volumes", "/dev/shm"}, folder) {
		return "", errors.New("choose a dedicated download folder")
	}
	for _, root := range []string{"/sys", "/proc", "/etc", "/private/etc", "/boot", "/usr", "/bin", "/sbin", "/System", "/Library"} {
		if overlaps(folder, root) {
			return "", errors.New("choose a folder outside protected system locations")
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" && home != "/" {
		home, err = canonical(home)
		if err != nil {
			return "", err
		}
		for _, name := range []string{".ssh", ".gnupg", ".aws", ".config", ".local/share/gosync", "Library/LaunchAgents", "Library/Application Support/gosync"} {
			if overlaps(folder, filepath.Join(home, name)) {
				return "", errors.New("choose a folder outside private account data")
			}
		}
	}
	return folder, nil
}

func unavailableMount(folder string) bool {
	for _, root := range []string{"/mnt/", "/media/", "/Volumes/", "/run/media/"} {
		if strings.HasPrefix(folder, root) {
			return true
		}
	}
	return false
}

// Only unbound inboxes and explicit local choices can be created. A
// previously recorded path must still name the same owner, volume and inode.
func (m *Manager) bind(loc location, create bool, need int64) (location, error) {
	if loc.Folder == "" {
		return loc, folderError(errors.New("select a local folder"))
	}
	folder, err := m.destination(loc.Folder)
	if err != nil {
		return loc, folderError(err)
	}
	if loc.Volume == (diskID{}) && create && !unavailableMount(folder) {
		if err := os.MkdirAll(folder, 0700); err != nil {
			return loc, folderError(err)
		}
	}
	loc.Folder = folder
	dir, err := loc.open(need)
	if err != nil {
		return loc, err
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil {
		return loc, folderError(err)
	}
	loc.Volume, err = identity(info)
	return loc, folderError(err)
}

func (loc location) open(need int64) (*os.File, error) {
	dir, err := os.OpenFile(loc.Folder, os.O_RDONLY|noFollow|directoryOnly, 0)
	if err != nil {
		return nil, folderError(err)
	}
	info, err := dir.Stat()
	if err == nil {
		err = loc.check(info, true)
	}
	if err == nil {
		err = capacity(dir, need)
	}
	if err != nil {
		dir.Close()
		return nil, folderError(err)
	}
	return dir, nil
}

func (loc location) check(info os.FileInfo, write bool) error {
	id, err := identity(info)
	if err != nil {
		return err
	}
	if loc.Volume != (diskID{}) && id != loc.Volume {
		return errors.New("directory changed or drive disconnected")
	}
	if write && (info.Mode().Perm()&0700 != 0700 || info.Mode().Perm()&0002 != 0) {
		return errors.New("choose a writable folder without public write access")
	}
	return nil
}

func (p *payload) root(write bool) (*os.Root, error) {
	root, err := os.OpenRoot(p.folder)
	if err != nil {
		return nil, folderError(err)
	}
	info, err := root.Stat(".")
	if err == nil {
		err = (location{Volume: p.volume}).check(info, write)
	}
	if err != nil {
		root.Close()
		return nil, folderError(err)
	}
	return root, nil
}

// Rename via checked directory descriptors. Never follow a path that was
// swapped between the last validation and publication.
// An accepted reservation is not a permanent write grant. Recheck the
// sender and pinned directory under the policy lock at the exclusive rename.
// Renaming a label or granting a different sender leaves this copy intact.
// Local choices and the inbox have no ID and stay under local control.
func (p receiving) allowsPublication(origin string, to location) bool {
	if to.ID == "" {
		return true
	}
	return slices.ContainsFunc(p.Entries, func(e entry) bool {
		return e.ID == to.ID && e.Volume == to.Volume && e.Folder == to.Folder && e.permits(origin)
	})
}

var errPublicationDenied = folderError(errors.New("destination permission changed, choose a local folder"))

func (m *Manager) publishAt(origin string, from location, base string, to location, name string) error {
	if filepath.Base(base) != base || filepath.Base(name) != name || !filepath.IsLocal(base) || !filepath.IsLocal(name) {
		return errors.New("invalid output name")
	}
	src, err := from.open(0)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := to.open(0)
	if err != nil {
		return err
	}
	defer dst.Close()
	if to.ID != "" {
		m.policyMu.RLock()
		if !m.policy.allowsPublication(origin, to) {
			m.policyMu.RUnlock()
			return errPublicationDenied
		}
	}
	err = publish.Rename(src, base, dst, name)
	if to.ID != "" {
		m.policyMu.RUnlock()
	}
	if err != nil {
		return folderError(err)
	}
	if err = dst.Sync(); err != nil {
		return folderError(err)
	}
	if from.Volume != to.Volume {
		return folderError(src.Sync())
	}
	return nil
}
