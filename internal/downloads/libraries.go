package downloads

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Shared libraries belong to the receiver's service configuration. Persist
// only their pinned directories, opaque IDs and a digest of the grant. Never
// restore write access from disk when a host starts without that deployment.
func (e entry) permits(origin string) bool {
	if e.ServiceGrant == "" {
		return slices.Contains(e.Senders, origin)
	}
	return validID(origin) && (e.allOrigins() || slices.Contains(e.origins, origin))
}

func (e entry) allOrigins() bool {
	return len(e.origins) == 1 && e.origins[0] == "*"
}

func (m *Manager) loadLibraries() error {
	if m.cfg.Lifetime.Temporary() {
		return nil
	}
	p := m.policy
	previous := make(map[string]entry)
	p.Entries = nil
	for _, e := range m.policy.Entries {
		if e.ServiceGrant == "" {
			p.Entries = append(p.Entries, e)
		} else {
			previous[e.Folder] = e
		}
	}
	raw := strings.TrimSpace(m.cfg.Destinations)
	access := strings.TrimSpace(m.cfg.Origins)
	if raw == "" && access == "" {
		if len(previous) == 0 {
			return nil
		}
		return m.storePolicy(p)
	}
	if m.cfg.Private || raw == "" || access == "" {
		return errors.New("set GOSYNC_DESTINATIONS and GOSYNC_ORIGINS together on a network service")
	}
	origins := strings.Split(access, ",")
	if len(origins) > maxMembers {
		return errors.New("too many origins")
	}
	if access != "*" {
		for i, id := range origins {
			id = strings.TrimSpace(id)
			if !validID(id) || id == m.cfg.Device.ID {
				return errors.New("GOSYNC_ORIGINS must be full device IDs separated by commas, or * for every authenticated origin")
			}
			origins[i] = id
		}
		origins = unique(origins)
	}
	grant := fingerprint([]byte(strings.Join(origins, ",")))
	inbox := m.current().Inbox
	// A fresh inbox may already exist under two bind-mount names. Compare
	// its identity as well as its path without creating it on first launch.
	if inbox.Volume == (diskID{}) && inbox.Folder != "" {
		inbox, _ = m.bind(inbox, false, 0)
	}
	for line := range strings.SplitSeq(raw, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		label, path, ok := strings.Cut(line, "=")
		label, path = strings.TrimSpace(label), strings.TrimSpace(path)
		if !ok || !validLabel(label) || path == "" {
			return errors.New("use one Label=/absolute/folder per line in GOSYNC_DESTINATIONS")
		}
		if len(p.Entries) >= maxMembers {
			return errors.New("too many destinations")
		}
		folder, err := m.destination(path)
		if err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
		e, known := previous[folder]
		if !known {
			// Never create a path or adopt a replacement for a missing volume.
			loc, err := m.bind(location{Folder: folder}, false, 0)
			if err != nil {
				return fmt.Errorf("%s: %w", label, err)
			}
			e.location = loc
			e.ID = fingerprint([]byte(rand.Text()))
		}
		if overlaps(inbox.Folder, folder) || inbox.Volume == e.Volume || overlaps(m.cfg.Folder, folder) || p.Admin.overlapsInbox(e.location) {
			return fmt.Errorf("%s overlaps the default inbox", label)
		}
		for _, other := range p.Entries {
			if strings.EqualFold(other.Label, label) || overlaps(other.Folder, folder) || other.Volume == e.Volume {
				return fmt.Errorf("%s: choose unique labels and separate directories", label)
			}
		}
		if e.Label != label || e.ServiceGrant != grant {
			p.Revision++
			e.Revision = p.Revision
		}
		e.Label, e.ServiceGrant, e.origins = label, grant, origins
		p.Entries = append(p.Entries, e)
	}
	return m.storePolicy(p)
}
