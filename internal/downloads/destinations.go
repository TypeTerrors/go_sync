package downloads

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/statefile"
)

// Separate from the legacy temporary-folder policy. Peers see only the
// projection produced by the authenticated destination RPC.
type receiving struct {
	Admin       adminPolicy          `json:",omitzero"`
	Preferences map[string]dm.Choice `json:",omitempty"`
	Mode        string
	Inbox       location
	Entries     []entry
	Revision    uint64
}

type entry struct {
	location
	ServiceGrant string `json:",omitempty"`
	origins      []string
	Senders      []string
	ShowPath     bool
}

func (m *Manager) policyPath() string { return filepath.Join(m.cfg.StateDir, "receiving.json") }

// SavedReceiving returns just the overrides that the host would apply over
// its startup flags. Setup must not create a manager or probe any inboxes.
func SavedReceiving(profile string) (mode, folder string, err error) {
	root, err := os.OpenRoot(profile)
	if err != nil {
		return "", "", err
	}
	defer root.Close()
	name := filepath.Join("state", "downloads", "receiving.json")
	st, err := root.Lstat(name)
	if os.IsNotExist(err) {
		return "", "", nil
	}
	if err != nil || !st.Mode().IsRegular() {
		return "", "", errors.New("unavailable download receiving policy")
	}
	b, err := root.ReadFile(name)
	if err != nil {
		return "", "", err
	}
	var p receiving
	if json.Unmarshal(b, &p) != nil || p.Mode != "" && !validMode(p.Mode) ||
		p.Inbox.Folder != "" && !filepath.IsAbs(p.Inbox.Folder) {
		return "", "", errors.New("invalid download receiving policy")
	}
	return p.Mode, p.Inbox.Folder, nil
}

func (m *Manager) loadPolicy() error {
	b, err := os.ReadFile(m.policyPath())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal(b, &m.policy); err != nil {
		return err
	}
	p := m.policy
	if p.Mode != "" && !validMode(p.Mode) {
		return errors.New("unknown download receive policy")
	}
	if len(p.Entries) > maxMembers || len(p.Preferences) > maxMembers {
		return errors.New("too many destinations")
	}
	for id, choice := range p.Preferences {
		if !validID(id) || id == m.cfg.Device.ID || !validID(choice.ID) || choice.Revision == 0 || !validLabel(choice.Label) {
			return errors.New("invalid remembered destination")
		}
	}
	seen := map[string]bool{}
	for _, e := range p.Entries {
		if !validID(e.ID) || seen[e.ID] || e.Revision == 0 || e.Revision > p.Revision || !validLabel(e.Label) || e.Folder == "" || e.Volume == (diskID{}) {
			return errors.New("invalid saved destination")
		}
		seen[e.ID] = true
	}
	// An explicit standalone launch flag changes the saved default. A
	// routine restart with inherited options preserves live UI changes.
	if m.cfg.ResetMode {
		p.Mode = ""
	}
	if m.cfg.ResetFolder && !sameInbox(p.Inbox.Folder, m.cfg.Folder) {
		p.Inbox = location{}
	}
	if m.cfg.ResetMode || m.cfg.ResetFolder {
		return m.storePolicy(p)
	}
	return nil
}

func (m *Manager) storePolicy(p receiving) error {
	if err := statefile.Write(m.policyPath(), p); err != nil {
		return err
	}
	m.policy = p
	m.settingsRevision = newSettingsRevision()
	return nil
}

// Published policy slices are immutable. Never hold this lock while acquiring
// the peer registry or a job mutex.
func (m *Manager) current() receiving {
	m.policyMu.RLock()
	defer m.policyMu.RUnlock()
	return m.currentLocked()
}

func (m *Manager) currentLocked() receiving {
	p := m.policy
	if p.Mode == "" {
		p.Mode = m.cfg.Device.Mode
	}
	if m.cfg.Private || m.cfg.Lifetime.Temporary() {
		p.Mode = "off"
	}
	if p.Inbox.Folder == "" {
		p.Inbox = location{Folder: m.cfg.Folder, Label: "Default inbox"}
	}
	return p
}

func (m *Manager) device() dm.Peer {
	d := m.cfg.Device
	d.Mode = m.current().Mode
	return d
}

func (m *Manager) inbox(original location, need int64) (location, error) {
	m.policyMu.Lock()
	defer m.policyMu.Unlock()
	p := m.policy
	if p.Inbox.Folder == "" {
		p.Inbox = location{Folder: m.cfg.Folder, Label: "Default inbox"}
	}
	if !sameInbox(original.Folder, p.Inbox.Folder) {
		return m.bind(original, true, need)
	}
	loc, err := m.bind(p.Inbox, true, need)
	if err != nil {
		return p.Inbox, err
	}
	if loc != m.policy.Inbox {
		p.Inbox = loc
		err = m.storePolicy(p)
	}
	return loc, err
}

func validMode(mode string) bool {
	return mode == "automatic" || mode == "off" || mode == "manual"
}

func validLabel(label string) bool {
	return strings.TrimSpace(label) == label && label != "" && utf8.ValidString(label) && utf8.RuneCountInString(label) <= 40 &&
		!strings.EqualFold(label, "Default inbox") && !strings.ContainsAny(label, "/\\") &&
		strings.IndexFunc(label, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}

func (m *Manager) describe(loc location) dm.Destination {
	d := dm.Destination{ID: loc.ID, Label: loc.Label, Path: loc.Folder, Revision: loc.Revision, Available: true}
	_, err := m.bind(loc, false, 0)
	if err != nil {
		if loc.Volume == (diskID{}) && loc.Folder != "" && errors.Is(err, os.ErrNotExist) && !unavailableMount(loc.Folder) {
			// The initial inbox is normally created by the first download.
			return d
		}
		d.Available = false
		d.Issue = "Unavailable · check the drive, ownership and free space"
	}
	return d
}

func (m *Manager) directory() dm.DestinationBook {
	p := m.current()
	book := dm.DestinationBook{Default: m.describe(p.Inbox), Private: m.cfg.Private, Device: m.cfg.Device, Entries: []dm.Destination{}}
	book.Device.Mode = p.Mode
	book.Preferences = maps.Clone(p.Preferences)
	for _, e := range p.Entries {
		d := m.describe(e.location)
		d.Senders = slices.Clone(e.Senders)
		if e.ServiceGrant != "" {
			d.Managed, d.AllOrigins = true, e.allOrigins()
			if !d.AllOrigins {
				d.Senders = slices.Clone(e.origins)
			}
		}
		d.ShowPath = e.ShowPath
		book.Entries = append(book.Entries, d)
	}
	return book
}

func (m *Manager) Destinations(ctx context.Context, req dm.DestinationRequest) (dm.DestinationBook, error) {
	if err := ctx.Err(); err != nil {
		return dm.DestinationBook{}, err
	}
	if req.Peer != "" {
		if req.Action == "remember" || req.Action == "reset" {
			if err := m.setPreference(ctx, req); err != nil {
				return dm.DestinationBook{}, err
			}
			return m.directory(), nil
		}
		if req.Action != "list" {
			return dm.DestinationBook{}, errors.New("only local destinations can be edited")
		}
		return m.remoteDirectory(ctx, req.Peer)
	}
	if req.Action != "list" {
		if m.cfg.Lifetime.Temporary() {
			return dm.DestinationBook{}, errors.New("start gosync --service to change receiving settings")
		}
		if err := m.edit(req); err != nil {
			return dm.DestinationBook{}, err
		}
	}
	return m.directory(), nil
}

func (m *Manager) edit(req dm.DestinationRequest) error {
	m.policyMu.Lock()
	defer m.policyMu.Unlock()
	return m.editLocked(req)
}

// The remote settings protocol can reach only the subset explicitly
// authorized by the receiver. Both paths share validation and persistence.
func (m *Manager) editLocked(req dm.DestinationRequest) error {
	if len(req.Senders) > maxMembers {
		return errors.New("too many senders")
	}
	for _, id := range req.Senders {
		if !validID(id) || id == m.cfg.Device.ID {
			return errors.New("use the sender's full device ID")
		}
	}
	p := m.policy
	p.Revision++
	p.Entries = slices.Clone(p.Entries)
	index := slices.IndexFunc(p.Entries, func(e entry) bool { return e.ID == req.ID })
	if req.Action == "add" || req.Action == "rename" {
		req.Label = strings.TrimSpace(req.Label)
		if !validLabel(req.Label) {
			return errors.New("use a unique printable label of 1–40 characters without slashes")
		}
		for i, e := range p.Entries {
			if (req.Action == "add" || i != index) && strings.EqualFold(e.Label, req.Label) {
				return errors.New("that destination name is already in use")
			}
		}
	}
	switch req.Action {
	case "mode":
		if !validMode(req.Mode) {
			return errors.New("choose automatic, manual or off")
		}
		if m.cfg.Private && req.Mode != "off" {
			return errors.New("pair with a secure group before enabling receipt")
		}
		p.Mode = req.Mode
	case "default", "add":
		if req.Action == "add" && len(p.Entries) >= maxMembers {
			return errors.New("too many named destinations")
		}
		if req.Path == "" {
			return errors.New("choose a local folder")
		}
		loc, err := m.bind(location{Folder: req.Path}, true, 0)
		if err != nil {
			return err
		}
		for _, e := range p.Entries {
			if overlaps(e.Folder, loc.Folder) || e.Volume == loc.Volume {
				return errors.New("choose a folder separate from existing named destinations")
			}
		}
		if req.Action == "add" && p.Admin.overlapsInbox(loc) {
			return errors.New("choose a folder separate from approved inboxes")
		}
		if req.Action == "default" {
			loc.Label = "Default inbox"
			p.Inbox = loc
		} else {
			inbox := p.Inbox.Folder
			if inbox == "" {
				inbox = m.cfg.Folder
			}
			if inbox != "" && overlaps(inbox, loc.Folder) {
				return errors.New("choose a folder separate from the default inbox")
			}
			loc.Label = req.Label
			loc.ID = fingerprint([]byte(rand.Text()))
			loc.Revision = p.Revision
			p.Entries = append(p.Entries, entry{location: loc, Senders: unique(req.Senders), ShowPath: req.ShowPath})
		}
	case "rename", "remove", "allow", "revoke", "display":
		if index < 0 {
			return errors.New("unknown destination")
		}
		e := &p.Entries[index]
		if e.ServiceGrant != "" {
			return errors.New("this destination is managed by the service configuration")
		}
		if req.Revision != 0 && req.Revision != e.Revision {
			return errors.New("destination changed, refresh and select it again")
		}
		e.Revision = p.Revision
		switch req.Action {
		case "rename":
			e.Label = req.Label
		case "remove":
			p.Admin = p.Admin.without(e.ID)
			p.Entries = slices.Delete(p.Entries, index, index+1)
		case "allow", "revoke":
			if len(req.Senders) == 0 {
				return errors.New("select at least one sender")
			}
			if req.Action == "allow" {
				e.Senders = unique(append(slices.Clone(e.Senders), req.Senders...))
				if len(e.Senders) > maxMembers {
					return errors.New("too many senders")
				}
			} else {
				e.Senders = slices.DeleteFunc(slices.Clone(e.Senders), func(id string) bool { return slices.Contains(req.Senders, id) })
			}
		case "display":
			e.ShowPath = req.ShowPath
		}
	default:
		return fmt.Errorf("unknown destination action %q", req.Action)
	}
	return m.storePolicy(p)
}

func unique(ids []string) []string {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	return slices.Compact(ids)
}
