package downloads

import (
	"context"
	"errors"
	"os"
	"slices"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	errSettingsDenied   = status.Error(codes.PermissionDenied, "settings access refused")
	errSettingsRejected = status.Error(codes.FailedPrecondition, "receiver rejected this choice")
	errSettingsWrite    = status.Error(codes.Internal, "could not confirm saved settings")
)

// The caller is the TLS leaf. Only our own YOLO transport, which requires
// a separate password proof, can substitute for a local settings grant.
func (s *service) PeerSettings(ctx context.Context, q *pb.PeerSettingsRequest) (*pb.PeerSettingsReply, error) {
	id, err := remoteID(ctx)
	if err != nil {
		return nil, err
	}
	m := s.host
	if !m.canDelegate() || q.GetReceiver() != m.cfg.Device.ID || id == m.cfg.Device.ID {
		return nil, errSettingsDenied
	}
	snapshot, err := m.authorizeSettings(ctx, id, q)
	if err != nil {
		return nil, err
	}
	// Availability probes may block on an external volume. Build the
	// response from one immutable snapshot outside the write lock.
	reply := m.settingsReply(snapshot)
	if q.Browse != nil {
		reply.Folder, err = m.browseFolders(ctx, snapshot, q.Browse)
		if err != nil {
			return nil, err
		}
		m.policyMu.RLock()
		current := m.settingsRevision
		m.policyMu.RUnlock()
		if current != snapshot.revision {
			return nil, status.Error(codes.Aborted, "settings changed, refresh before browsing")
		}
	}
	return reply, nil
}

type settingsSnapshot struct {
	policy   receiving
	grant    dm.AdminGrant
	revision string
}

func (m *Manager) authorizeSettings(ctx context.Context, id string, q *pb.PeerSettingsRequest) (settingsSnapshot, error) {
	m.policyMu.Lock()
	defer m.policyMu.Unlock()
	if err := ctx.Err(); err != nil {
		return settingsSnapshot{}, err
	}
	p := m.currentLocked()
	g, ok := p.adminGrant(id, m.cfg.Device.ID)
	if m.yolo() {
		// Never persist group access as an individual grant. Sender rules
		// still need explicit delegation. Service mappings stay local.
		g.Device, g.Mode, g.Inboxes, g.Rename = id, true, nil, nil
		for _, i := range p.Admin.Inboxes {
			g.Inboxes = append(g.Inboxes, i.ID)
		}
		for _, e := range p.Entries {
			if e.ServiceGrant == "" {
				g.Rename = append(g.Rename, e.ID)
			}
		}
	} else if !ok || q.Browse != nil || q.GetFolder() != nil {
		return settingsSnapshot{}, errSettingsDenied
	}
	if len(q.ProtoReflect().GetUnknown()) != 0 || q.Edit != nil && q.Browse != nil || q.Edit == nil && q.Browse == nil && q.Revision != "" {
		return settingsSnapshot{}, status.Error(codes.InvalidArgument, "unsupported settings request")
	}
	if (q.Edit != nil || q.Browse != nil) && (q.Revision == "" || q.Revision != m.settingsRevision) {
		return settingsSnapshot{}, status.Error(codes.Aborted, "settings changed, refresh before editing")
	}
	if q.Edit != nil {
		if err := m.applyDelegated(ctx, p, g, q); err != nil {
			return settingsSnapshot{}, err
		}
		p = m.currentLocked()
	}
	return settingsSnapshot{p, g, m.settingsRevision}, nil
}

func (p receiving) adminGrant(id, receiver string) (dm.AdminGrant, bool) {
	var grant dm.AdminGrant
	if p.Admin.Receiver != receiver || len(p.Admin.Grants) > maxMembers || len(p.Admin.Inboxes) > maxMembers {
		return grant, false
	}
	for _, g := range p.Admin.Grants {
		if g.Device == id {
			if grant.Device != "" || p.validGrant(g) != nil {
				return dm.AdminGrant{}, false
			}
			grant = g
		}
	}
	return grant, grant.Device != ""
}

func (m *Manager) approvedInbox(p receiving, i location) bool {
	if i.Volume == (diskID{}) || !p.separateInbox(i) {
		return false
	}
	loc, err := m.bind(i, false, 0)
	return err == nil && loc == i
}

func (m *Manager) settingsReply(s settingsSnapshot) *pb.PeerSettingsReply {
	p, g, revision := s.policy, s.grant, s.revision
	reply := &pb.PeerSettingsReply{Receiver: m.cfg.Device.ID, Revision: revision, Mode: p.Mode, CanChangeMode: g.Mode}
	if m.yolo() {
		reply.Yolo = true
		if m.visibleFolder(p, p.Inbox.Folder) {
			reply.InboxPath = p.Inbox.Folder
		}
	}
	for _, i := range p.Admin.Inboxes {
		if slices.Contains(g.Inboxes, i.ID) {
			selected := sameInbox(p.Inbox.Folder, i.Folder) && (p.Inbox.Volume == (diskID{}) || p.Inbox.Volume == i.Volume)
			reply.Inboxes = append(reply.Inboxes, &pb.PeerInbox{Choice: &pb.PeerLabel{Id: i.ID, Label: i.Label}, Selected: selected, Available: m.approvedInbox(p, i)})
		}
	}
	for _, e := range p.Entries {
		if e.ServiceGrant != "" {
			continue
		}
		d := &pb.PeerDestination{Choice: &pb.PeerLabel{Id: e.ID, Label: e.Label}, CanRename: slices.Contains(g.Rename, e.ID)}
		for _, pair := range g.Access {
			if pair.Destination == e.ID {
				d.Rules = append(d.Rules, &pb.PeerSenderRule{Destination: e.ID, Sender: pair.Sender, Allowed: e.permits(pair.Sender)})
			}
		}
		if d.CanRename || len(d.Rules) > 0 {
			reply.Destinations = append(reply.Destinations, d)
		}
	}
	return reply
}

// Only enumerated operations cross this boundary. Directory edits require
// a fresh, receiver-issued proof for the exact caller and filesystem object.
func (m *Manager) applyDelegated(ctx context.Context, p receiving, g dm.AdminGrant, q *pb.PeerSettingsRequest) error {
	var req dm.DestinationRequest
	switch change := q.Edit.(type) {
	case *pb.PeerSettingsRequest_Folder:
		if !m.yolo() {
			return errSettingsDenied
		}
		return m.changeFolder(ctx, p, g.Device, change.Folder)
	case *pb.PeerSettingsRequest_Mode:
		if !g.Mode {
			return errSettingsDenied
		}
		if !validMode(change.Mode) {
			return errSettingsRejected
		}
		req = dm.DestinationRequest{Action: "mode", Mode: change.Mode}
	case *pb.PeerSettingsRequest_Inbox:
		if !slices.Contains(g.Inboxes, change.Inbox) {
			return errSettingsDenied
		}
		for _, i := range p.Admin.Inboxes {
			if i.ID != change.Inbox {
				continue
			}
			if !m.approvedInbox(p, i) {
				return errSettingsRejected
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			// Preserve the exact approved directory pin. No mkdir and no
			// binding to a different inode after validation.
			next := m.policy
			next.Inbox = location{Folder: i.Folder, Volume: i.Volume, Label: "Default inbox"}
			next.Revision++
			if err := m.storePolicy(next); err != nil {
				return errSettingsWrite
			}
			return nil
		}
		return errSettingsRejected
	case *pb.PeerSettingsRequest_Rename:
		d := change.Rename
		if d == nil || !slices.Contains(g.Rename, d.Id) || !p.editable(d.Id) {
			return errSettingsDenied
		}
		if !validLabel(d.Label) || len(d.ProtoReflect().GetUnknown()) != 0 {
			return errSettingsRejected
		}
		req = dm.DestinationRequest{Action: "rename", ID: d.Id, Label: d.Label}
	case *pb.PeerSettingsRequest_SenderRule:
		r := change.SenderRule
		if r == nil || !p.editable(r.Destination) || !slices.Contains(g.Access, dm.SenderPair{Destination: r.Destination, Sender: r.Sender}) {
			return errSettingsDenied
		}
		if len(r.ProtoReflect().GetUnknown()) != 0 {
			return errSettingsRejected
		}
		req = dm.DestinationRequest{Action: "revoke", ID: r.Destination, Senders: []string{r.Sender}}
		if r.Allowed {
			req.Action = "allow"
		}
	default:
		return errSettingsRejected
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.editLocked(req); err != nil {
		var path *os.PathError
		var link *os.LinkError
		if errors.As(err, &path) || errors.As(err, &link) {
			return errSettingsWrite
		}
		return errSettingsRejected
	}
	return nil
}
