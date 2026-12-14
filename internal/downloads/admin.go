package downloads

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"

	"github.com/TypeTerrors/go_sync/internal/autolan"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

// Delegations are bound to this certificate and stored with the settings
// they guard. Changing the receiver identity cannot inherit earlier grants.
type adminPolicy struct {
	Receiver string
	Inboxes  []location
	Grants   []dm.AdminGrant
}

func newSettingsRevision() string { return fingerprint([]byte(rand.Text())) }

func (m *Manager) privateGroup() bool {
	return !m.cfg.Private && (m.cfg.LAN == nil || m.cfg.LAN.Mode() == "named" || m.yolo())
}

func (m *Manager) yolo() bool {
	return !m.cfg.Private && m.cfg.LAN != nil && m.cfg.LAN.Mode() == autolan.YOLO
}

func (m *Manager) canDelegate() bool {
	return m.privateGroup() && m.cfg.Lifetime != nil && !m.cfg.Lifetime.Temporary()
}

func (a adminPolicy) overlapsInbox(loc location) bool {
	return slices.ContainsFunc(a.Inboxes, func(i location) bool {
		return i.Volume == loc.Volume || overlaps(i.Folder, loc.Folder)
	})
}

func (a adminPolicy) without(id string) adminPolicy {
	a.Inboxes = slices.DeleteFunc(slices.Clone(a.Inboxes), func(i location) bool { return i.ID == id })
	a.Grants = slices.Clone(a.Grants)
	for i := range a.Grants {
		g := &a.Grants[i]
		g.Inboxes = slices.DeleteFunc(slices.Clone(g.Inboxes), func(s string) bool { return s == id })
		g.Rename = slices.DeleteFunc(slices.Clone(g.Rename), func(s string) bool { return s == id })
		g.Access = slices.DeleteFunc(slices.Clone(g.Access), func(pair dm.SenderPair) bool { return pair.Destination == id })
	}
	return a
}

func (p receiving) editable(id string) bool {
	return validID(id) && slices.ContainsFunc(p.Entries, func(e entry) bool { return e.ID == id && e.ServiceGrant == "" })
}

func (p receiving) validGrant(g dm.AdminGrant) error {
	if !validID(g.Device) || g.Device == p.Admin.Receiver {
		return errors.New("choose another device by its full ID")
	}
	if len(g.Inboxes) > maxMembers || len(g.Rename) > maxMembers || len(g.Access) > maxMembers {
		return errors.New("too many delegated settings")
	}
	for _, id := range g.Inboxes {
		if !validID(id) || !slices.ContainsFunc(p.Admin.Inboxes, func(i location) bool { return i.ID == id }) {
			return errors.New("select a receiver-approved inbox ID")
		}
	}
	for _, id := range g.Rename {
		if !p.editable(id) {
			return errors.New("select a locally managed destination to rename")
		}
	}
	for i, pair := range g.Access {
		if !p.editable(pair.Destination) || !validID(pair.Sender) || pair.Sender == p.Admin.Receiver || pair.Sender == g.Device || slices.Contains(g.Access[:i], pair) {
			return errors.New("choose a unique local destination and another sender ID for each access rule")
		}
	}
	return nil
}

func cloneGrant(g dm.AdminGrant) dm.AdminGrant {
	g.Inboxes = unique(g.Inboxes)
	g.Rename = unique(g.Rename)
	g.Access = slices.Clone(g.Access)
	return g
}

// Only a same-user socket can call Admin. The remote protocol has no
// operation to create grants, register paths or change these limits.
func (m *Manager) Admin(ctx context.Context, q dm.AdminRequest) (dm.AdminBook, error) {
	m.policyMu.Lock()
	defer m.policyMu.Unlock()
	var out dm.AdminBook
	if err := ctx.Err(); err != nil {
		return out, err
	}
	p := m.policy
	a := p.Admin
	if q.Action != "list" && q.Action != "revoke" && q.Action != "inbox-remove" {
		if !m.canDelegate() {
			return out, errors.New("administrator grants require a private standalone GoSync service")
		}
		if a.Receiver != "" && a.Receiver != m.cfg.Device.ID {
			return out, errors.New("remove the old administrator grants and inbox choices on this receiver first")
		}
		a.Receiver = m.cfg.Device.ID
	}
	switch q.Action {
	case "list":
	case "grant":
		g := cloneGrant(q.Grant)
		p.Admin = a
		if err := p.validGrant(g); err != nil {
			return out, err
		}
		a.Grants = slices.DeleteFunc(slices.Clone(a.Grants), func(other dm.AdminGrant) bool { return other.Device == g.Device })
		if len(a.Grants) >= maxMembers {
			return out, errors.New("too many administrators")
		}
		a.Grants = append(a.Grants, g)
	case "revoke":
		a.Grants = slices.DeleteFunc(slices.Clone(a.Grants), func(g dm.AdminGrant) bool { return g.Device == q.ID })
		if len(a.Grants) == len(p.Admin.Grants) {
			return out, errors.New("unknown administrator ID")
		}
	case "inbox-add":
		if len(a.Inboxes) >= maxMembers || !validLabel(q.Label) || slices.ContainsFunc(a.Inboxes, func(i location) bool { return strings.EqualFold(i.Label, q.Label) }) {
			return out, errors.New("choose a unique inbox label of 1–40 printable characters")
		}
		loc, err := m.bind(location{Folder: q.Path, Label: q.Label, ID: fingerprint([]byte(rand.Text()))}, false, 0)
		if err != nil {
			return out, err
		}
		if a.overlapsInbox(loc) || !p.separateInbox(loc) {
			return out, errors.New("choose an inbox separate from named destinations and other inbox choices")
		}
		a.Inboxes = append(slices.Clone(a.Inboxes), loc)
	case "inbox-remove":
		a = a.without(q.ID)
		if len(a.Inboxes) == len(p.Admin.Inboxes) {
			return out, errors.New("unknown inbox choice")
		}
	default:
		return out, errors.New("unknown local administrator action")
	}
	if q.Action != "list" {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if len(a.Inboxes)+len(a.Grants) == 0 {
			a = adminPolicy{}
		}
		p.Admin = a
		if err := m.storePolicy(p); err != nil {
			return out, err
		}
	}
	out.Receiver, out.YOLO = m.cfg.Device.ID, m.yolo()
	for _, g := range a.Grants {
		out.Grants = append(out.Grants, cloneGrant(g))
	}
	for _, loc := range a.Inboxes {
		out.Inboxes = append(out.Inboxes, m.describe(loc))
	}
	return out, nil
}

// Even a locally registered inbox must never become a way around a named
// destination's sender restrictions. Check the path and pinned disk identity.
func (p receiving) separateInbox(loc location) bool {
	return !slices.ContainsFunc(p.Entries, func(e entry) bool {
		return overlaps(loc.Folder, e.Folder) || loc.Volume == e.Volume
	})
}
