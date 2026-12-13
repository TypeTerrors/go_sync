package downloads

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"strings"
	"time"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// A forwarded progress report is never a capability or a dial target.
func (m *Manager) direct(id string) (dm.Peer, pb.DownloadServiceClient, error) {
	p, client, err := m.directLink(id)
	if err != nil {
		return p, nil, err
	}
	if !p.Destinations {
		return p, nil, errors.New("update the receiver to choose a destination")
	}
	if p.Mode == "off" {
		return p, nil, errors.New("receiving is off")
	}
	return p, client, nil
}

// Settings can still be reached on a service whose receiving mode is off.
func (m *Manager) directLink(id string) (dm.Peer, pb.DownloadServiceClient, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var chosen *link
	for _, l := range m.links {
		if l.device.ID == id && (chosen == nil || l.device.LastSeen.After(chosen.device.LastSeen)) {
			chosen = l
		}
	}
	if chosen == nil || time.Since(chosen.device.LastSeen) > offlineAfter || m.closed {
		return dm.Peer{}, nil, errors.New("no direct connection to this receiver")
	}
	return chosen.device, chosen.client, nil
}

func authenticated(ctx context.Context, p *peer.Peer, want string) bool {
	got, err := remoteID(peer.NewContext(ctx, p))
	return err == nil && got == want
}

// The menu is a projection, never a serialized local book or filesystem
// browser. Availability errors cannot carry OS messages or private paths.
func (s *service) Destinations(ctx context.Context, q *pb.DestinationQuery) (*pb.DestinationMenu, error) {
	id, err := remoteID(ctx)
	if err != nil {
		return nil, err
	}
	m := s.host
	p := m.current()
	if q.GetReceiver() != m.cfg.Device.ID || id == m.cfg.Device.ID || p.Mode == "off" {
		return nil, status.Error(codes.PermissionDenied, "receiver unavailable")
	}
	menu := &pb.DestinationMenu{Receiver: m.cfg.Device.ID, Mode: p.Mode}
	for _, e := range p.Entries {
		if !e.permits(id) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		d := &pb.DestinationOption{Id: e.ID, Label: e.Label, Revision: e.Revision, Available: m.describe(e.location).Available}
		if e.ShowPath {
			// A short hint omits the user's home and volume ancestry.
			d.Hint = catalog.Clean(filepath.Base(e.Folder))
		}
		menu.Options = append(menu.Options, d)
	}
	return menu, nil
}

func (m *Manager) remoteDirectory(ctx context.Context, id string) (dm.DestinationBook, error) {
	var book dm.DestinationBook
	p, client, err := m.direct(id)
	if err != nil {
		return book, err
	}
	var target peer.Peer
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	menu, err := client.Destinations(ctx, &pb.DestinationQuery{Receiver: id}, grpc.Peer(&target))
	if err != nil || !authenticated(ctx, &target, id) || menu.GetReceiver() != id || !validMode(menu.Mode) || len(menu.Options) > maxMembers {
		return book, errors.New("cannot read approved destinations on this receiver")
	}
	p.Mode = menu.Mode
	book.Device = p
	if saved, ok := m.current().Preferences[id]; ok {
		book.Preferences = map[string]dm.Choice{id: saved}
	}
	book.Default = dm.Destination{Label: "Default inbox", Available: true}
	book.Entries = []dm.Destination{}
	seen := map[string]bool{}
	for _, entry := range menu.Options {
		if !validID(entry.GetId()) || seen[entry.Id] || entry.Revision == 0 || !validLabel(entry.Label) || len(entry.Hint) > 512 || strings.ContainsAny(entry.Hint, "/\\") {
			return dm.DestinationBook{}, errors.New("invalid destination menu")
		}
		seen[entry.Id] = true
		d := dm.Destination{ID: entry.Id, Label: entry.Label, Revision: entry.Revision, Path: catalog.Clean(entry.Hint), Available: entry.Available}
		if !entry.Available {
			d.Issue = "Unavailable · check the receiver"
		}
		book.Entries = append(book.Entries, d)
	}
	return book, nil
}

// Only direct reports to the origin may contain labels. Never return a
// local picker path or a label after that sender's permission was revoked.
func (j *job) publicLabel() string {
	if j.rec.Unresolved {
		return "Needs folder"
	}
	loc := j.rec.destination()
	if loc.ID == "" {
		if loc.Label == "Default inbox" {
			return loc.Label
		}
		return "Receiver choice"
	}
	for _, e := range j.host.current().Entries {
		if e.ID == loc.ID && e.permits(j.rec.Header.Origin) {
			return e.Label
		}
	}
	return "Receiver choice"
}

func (m *Manager) validRoutes(h manifest, choices map[string]dm.Choice) (map[string]dm.Choice, error) {
	if len(choices) == 0 {
		return nil, nil
	}
	if len(choices) > maxMembers || m.cfg.Private {
		return nil, errors.New("custom destinations require a paired receiver")
	}
	routes := make(map[string]dm.Choice, len(choices))
	for peer, d := range choices {
		if !validID(peer) || peer == h.Origin || !h.eligible(peer) {
			return nil, errors.New("choose an approved destination for an included device")
		}
		// A single-use default overrides a saved choice without erasing it.
		if d.ID == "" && d.Revision == 0 {
			continue
		}
		if !validID(d.ID) || d.Revision == 0 {
			return nil, errors.New("choose an approved destination for an included device")
		}
		// User-supplied labels cannot become proof of acceptance.
		routes[peer] = dm.Choice{ID: d.ID, Revision: d.Revision}
	}
	return routes, nil
}

// Remember only a currently advertised and available capability. A local
// preference grants no permission. Each later job needs its own signed,
// revision-checked reservation, even if no UI is attached.
func (m *Manager) setPreference(ctx context.Context, req dm.DestinationRequest) error {
	if !validID(req.Peer) || req.Peer == m.cfg.Device.ID {
		return errors.New("use the full receiver ID")
	}
	var choice dm.Choice
	if req.Action == "remember" {
		book, err := m.remoteDirectory(ctx, req.Peer)
		if err != nil {
			return err
		}
		for _, d := range book.Entries {
			if d.ID == req.ID && d.Revision == req.Revision && d.Available {
				choice = dm.Choice{ID: d.ID, Revision: d.Revision, Label: d.Label}
				break
			}
		}
		if choice.ID == "" {
			return errors.New("choose a currently available destination")
		}
	}
	m.policyMu.Lock()
	defer m.policyMu.Unlock()
	p := m.policy
	p.Preferences = maps.Clone(p.Preferences)
	if choice.ID == "" {
		delete(p.Preferences, req.Peer)
	} else {
		if p.Preferences == nil {
			p.Preferences = map[string]dm.Choice{}
		}
		p.Preferences[req.Peer] = choice
		if len(p.Preferences) > maxMembers {
			return errors.New("too many remembered receivers")
		}
	}
	return m.storePolicy(p)
}

// A selected receiver keeps its remembered route even while disconnected.
// An automatic job can still start alone. Late, untargeted arrivals without
// an explicit choice use the receiver's normal inbox.
func (m *Manager) withPreferences(h manifest, explicit map[string]dm.Choice) map[string]dm.Choice {
	saved := m.current().Preferences
	if len(saved) == 0 || m.cfg.Private {
		return explicit
	}
	choices := maps.Clone(explicit)
	if choices == nil {
		choices = map[string]dm.Choice{}
	}
	if len(h.Targets) != 0 {
		for _, id := range h.Targets {
			_, chosen := choices[id]
			if d, ok := saved[id]; ok && !chosen {
				choices[id] = d
			}
		}
		return choices
	}
	for _, p := range m.peers() {
		if _, ok := choices[p.ID]; ok || !p.Online || !p.Destinations || p.Mode == "off" || !h.eligible(p.ID) {
			continue
		}
		if d, ok := saved[p.ID]; ok {
			choices[p.ID] = d
		}
	}
	return choices
}

func sameRoutes(a, b map[string]dm.Choice) bool {
	if len(a) != len(b) {
		return false
	}
	for id, d := range a {
		if b[id].ID != d.ID || b[id].Revision != d.Revision {
			return false
		}
	}
	return true
}
