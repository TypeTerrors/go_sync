//go:build darwin || linux

package downloads

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/pathguard"
	pb "github.com/TypeTerrors/go_sync/proto"
	"golang.org/x/sys/unix"
)

// This process-local secret never crosses the wire. Bind the selection to
// both identities, the policy revision and the exact, previously opened
// directory. A rename or drive swap cannot redirect a reviewed choice.
var folderKey = []byte(rand.Text())

func (m *Manager) folderToken(caller, revision string, dir location, create bool) string {
	mac := hmac.New(sha256.New, folderKey)
	fmt.Fprintf(mac, "%s\x00%s\x00%s\x00%t\x00%d:%d\x00%s",
		m.cfg.Device.ID, caller, revision, create, dir.Volume.Device, dir.Volume.Inode, dir.Folder)
	return hex.EncodeToString(mac.Sum(nil)[:16])
}

// Open each component relative to its pinned parent. O_NOFOLLOW on only the
// last component would permit an intermediate link to escape a visible place.
func openFolder(folder string) (*os.File, error) {
	if !validFolderPath(folder) {
		return nil, errSettingsRejected
	}
	const flags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	fd, err := unix.Open("/", flags, 0)
	if err != nil {
		return nil, errSettingsRejected
	}
	for part := range strings.SplitSeq(folder[1:], "/") {
		child, err := unix.Openat(fd, part, flags, 0)
		unix.Close(fd)
		if err != nil {
			return nil, errSettingsRejected
		}
		fd = child
	}
	return os.NewFile(uintptr(fd), folder), nil
}

var driveLocations = []string{"/Volumes", "/mnt", "/media", "/run/media"}

func (m *Manager) places(p receiving) []string {
	var places []string
	add := func(folder string) {
		folder, err := folderSpelling(folder, runtime.GOOS)
		if err != nil || !validFolderPath(folder) || slices.ContainsFunc(places, func(place string) bool {
			return folder == place || strings.HasPrefix(folder, place+"/")
		}) {
			return
		}
		places = append(places, folder)
	}
	if home, err := os.UserHomeDir(); err == nil {
		add(home)
	}
	for _, root := range driveLocations {
		add(root)
	}
	// Only the configured directory itself, never its siblings or ancestors.
	for _, folder := range []string{m.cfg.Folder, p.Inbox.Folder} {
		if clean, err := m.destination(folder); err == nil {
			add(clean)
		}
	}
	return places
}

func visibleFolderName(name string) bool {
	switch strings.ToLower(name) {
	case "library", "applications", "launchagents", "launchdaemons", "bin", "sbin", "autostart":
		return false
	}
	return dm.ValidFolderName(name) && !strings.HasSuffix(strings.ToLower(name), ".app")
}

func (m *Manager) visibleFolder(p receiving, folder string) bool {
	if !validFolderPath(folder) {
		return false
	}
	for name := range strings.SplitSeq(folder[1:], "/") {
		if !visibleFolderName(name) {
			return false
		}
	}
	// Protect the actual objects, including alternate spellings on APFS and
	// Linux bind mounts. An inaccessible protected root is not a safe match.
	for _, root := range append([]string{m.cfg.StateDir}, m.cfg.Reserved...) {
		if root != "" {
			if inside, err := pathguard.Within(root, folder); err != nil || inside {
				return false
			}
		}
	}
	for _, e := range p.Entries {
		if e.ServiceGrant != "" {
			if inside, err := pathguard.Within(e.Folder, folder); err != nil || inside {
				return false
			}
		}
	}
	return true
}

func (m *Manager) openPlace(p receiving, places []string, folder string) (*os.File, error) {
	if !slices.ContainsFunc(places, func(root string) bool {
		return folder == root || strings.HasPrefix(folder, root+"/")
	}) {
		return nil, errSettingsRejected
	}
	dir, err := openFolder(folder)
	if err != nil {
		return nil, errSettingsRejected
	}
	if !m.visibleFolder(p, folder) {
		dir.Close()
		return nil, errSettingsRejected
	}
	return dir, nil
}

// A directory is selectable only if it already satisfies the same ownership,
// free space, storage and overlap checks as a locally chosen inbox.
func (m *Manager) inboxChoices(p receiving, dir *os.File) (loc location, selectOK, createOK bool) {
	loc.Folder = dir.Name()
	info, err := dir.Stat()
	if err != nil || loc.check(info, true) != nil || capacity(dir, 0) != nil {
		return loc, false, false
	}
	loc.Volume, err = identity(info)
	if err != nil || slices.Contains(driveLocations, loc.Folder) {
		return loc, false, false
	}
	return loc, m.approvedInbox(p, loc), true
}

func (m *Manager) browseFolders(ctx context.Context, s settingsSnapshot, q *pb.PeerFolderQuery) (*pb.PeerFolderPage, error) {
	if !m.yolo() || !validFolderQuery(q.Path, q.After) || len(q.ProtoReflect().GetUnknown()) != 0 {
		return nil, errSettingsRejected
	}
	places := m.places(s.policy)
	page := &pb.PeerFolderPage{Path: q.Path, FreeBytes: -1}
	if q.Path == "" {
		for _, root := range places {
			if dir, err := m.openPlace(s.policy, places, root); err == nil {
				dir.Close()
				page.Entries = append(page.Entries, root)
			}
		}
		return page, nil
	}
	dir, err := m.openPlace(s.policy, places, q.Path)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	if !slices.Contains(places, q.Path) {
		page.Parent = filepath.Dir(q.Path)
	}
	var st unix.Statfs_t
	if unix.Fstatfs(int(dir.Fd()), &st) == nil && st.Bsize > 0 {
		page.FreeBytes = max(0, int64(st.Bavail)*int64(st.Bsize))
	}
	loc, selectOK, createOK := m.inboxChoices(s.policy, dir)
	if selectOK {
		page.SelectToken = m.folderToken(s.grant.Device, s.revision, loc, false)
	}
	if createOK {
		page.CreateToken = m.folderToken(s.grant.Device, s.revision, loc, true)
	}
	// Readdir order isn't stable across platforms. Keep the smallest page
	// after the cursor in bounded memory, even for very large directories.
	var more bool
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		entries, err := dir.ReadDir(128)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errSettingsRejected
		}
		for _, e := range entries {
			name := e.Name()
			if !e.IsDir() || name <= q.After || !visibleFolderName(name) {
				continue
			}
			i, exists := slices.BinarySearch(page.Entries, name)
			if exists || more && i == maxFolderPage || !m.visibleFolder(s.policy, filepath.Join(q.Path, name)) {
				continue
			}
			page.Entries = slices.Insert(page.Entries, i, name)
			if len(page.Entries) > maxFolderPage {
				more = true
				page.Entries = page.Entries[:maxFolderPage]
			}
		}
	}
	if more {
		page.Next = page.Entries[maxFolderPage-1]
	}
	return page, nil
}

// Called with policyMu held after the receiver and revision checks. The
// only creation operation is a single, new child of a reviewed directory.
// Never replace, move or remove any existing item.
func (m *Manager) changeFolder(ctx context.Context, p receiving, caller string, choice *pb.PeerFolderChoice) error {
	if choice == nil || !validID(choice.Token) || !validFolderPath(choice.Path) || len(choice.ProtoReflect().GetUnknown()) != 0 {
		return errSettingsRejected
	}
	folder := choice.Path
	if choice.Create {
		folder = filepath.Dir(folder)
		if !visibleFolderName(filepath.Base(choice.Path)) {
			return errSettingsRejected
		}
	}
	dir, err := m.openPlace(p, m.places(p), folder)
	if err != nil {
		return err
	}
	defer dir.Close()
	loc, selectOK, createOK := m.inboxChoices(p, dir)
	expected := m.folderToken(caller, m.settingsRevision, loc, choice.Create)
	if !hmac.Equal([]byte(expected), []byte(choice.Token)) || choice.Create && !createOK || !choice.Create && !selectOK {
		return errSettingsRejected
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if choice.Create {
		target := location{Folder: choice.Path}
		if clean, err := m.destination(choice.Path); err != nil || clean != choice.Path || !p.separateInbox(target) {
			return errSettingsRejected
		}
		name := filepath.Base(choice.Path)
		if err := unix.Mkdirat(int(dir.Fd()), name, 0700); err != nil {
			return errSettingsRejected
		}
		fd, err := unix.Openat(int(dir.Fd()), name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return errSettingsWrite
		}
		child := os.NewFile(uintptr(fd), choice.Path)
		defer child.Close()
		loc, selectOK, _ = m.inboxChoices(p, child)
		if !selectOK {
			return errSettingsWrite
		}
	}
	next := m.policy
	loc.Label = "Default inbox"
	next.Inbox = loc
	next.Revision++
	if err := m.storePolicy(next); err != nil {
		return errSettingsWrite
	}
	return nil
}
