package downloads

import (
	"context"
	"errors"
	"slices"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

var (
	errInvalidEdit       = errors.New("choose one granted setting and refresh before editing")
	errSettingsUncertain = errors.New("result unknown · refresh the receiver before editing again")
	errSettingsOffline   = errors.New("offline · a direct connection to this receiver is required")
)

// gRPC can reconnect an existing link after a change of address. Check the
// new server certificate before sending a private edit, as well as the reply.
type settingsPin string

func (settingsPin) RequireTransportSecurity() bool { return true }
func (pin settingsPin) GetRequestMetadata(ctx context.Context, _ ...string) (map[string]string, error) {
	info, ok := credentials.RequestInfoFromContext(ctx)
	if !ok || !authenticated(ctx, &peer.Peer{AuthInfo: info.AuthInfo}, string(pin)) {
		return nil, status.Error(codes.Unauthenticated, "wrong receiver")
	}
	return nil, nil
}

func settingsWireRequest(req dm.SettingsRequest) (*pb.PeerSettingsRequest, error) {
	q := &pb.PeerSettingsRequest{Receiver: req.Peer, Revision: req.Revision}
	e := req.Edit
	switch {
	case !validID(req.Peer):
		return nil, errInvalidEdit
	case req.Browse != nil:
		b := req.Browse
		if e != nil || !validID(req.Revision) || !validFolderQuery(b.Path, b.After) {
			return nil, errInvalidEdit
		}
		q.Browse = &pb.PeerFolderQuery{Path: b.Path, After: b.After}
	case e == nil && req.Revision == "":
		return q, nil
	case e == nil || !validID(req.Revision):
		return nil, errInvalidEdit
	case e.Kind == "mode" && e.ID == "" && validMode(e.Value):
		q.Edit = &pb.PeerSettingsRequest_Mode{Mode: e.Value}
	case e.Kind == "inbox" && validID(e.ID) && e.Value == "":
		q.Edit = &pb.PeerSettingsRequest_Inbox{Inbox: e.ID}
	case (e.Kind == "folder" || e.Kind == "mkdir") && validID(e.ID) && validFolderPath(e.Value):
		q.Edit = &pb.PeerSettingsRequest_Folder{Folder: &pb.PeerFolderChoice{Token: e.ID, Path: e.Value, Create: e.Kind == "mkdir"}}
	case e.Kind == "rename" && validID(e.ID) && validLabel(e.Value):
		q.Edit = &pb.PeerSettingsRequest_Rename{Rename: &pb.PeerLabel{Id: e.ID, Label: e.Value}}
	case (e.Kind == "allow" || e.Kind == "revoke") && validID(e.ID) && validID(e.Value):
		q.Edit = &pb.PeerSettingsRequest_SenderRule{SenderRule: &pb.PeerSenderRule{Destination: e.ID, Sender: e.Value, Allowed: e.Kind == "allow"}}
	default:
		return nil, errInvalidEdit
	}
	return q, nil
}

func (m *Manager) PeerSettings(ctx context.Context, req dm.SettingsRequest) (dm.PeerSettings, error) {
	var zero dm.PeerSettings
	if !m.privateGroup() || req.Peer == m.cfg.Device.ID {
		return zero, errors.New("peer settings require a private group on both devices")
	}
	q, err := settingsWireRequest(req)
	if err != nil {
		return zero, err
	}
	if !m.yolo() && (q.Browse != nil || q.GetFolder() != nil) {
		return zero, errors.New("remote folder browsing requires a YOLO group")
	}
	device, client, err := m.directLink(req.Peer)
	if err != nil {
		return zero, errSettingsOffline
	}
	if device.Role == peerprofile.Interactive {
		return zero, errors.New("send only · start a receiving service on that device first")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var target peer.Peer
	response, err := client.PeerSettings(ctx, q, grpc.Peer(&target), grpc.PerRPCCredentials(settingsPin(req.Peer)), grpc.MaxCallRecvMsgSize(128<<10))
	if err != nil {
		return zero, settingsFailure(err, req.Edit != nil)
	}
	if authenticated(ctx, &target, req.Peer) && response.GetYolo() == m.yolo() {
		if result, ok := readSettings(req, response); ok {
			return result, nil
		}
	}
	if req.Edit != nil {
		return zero, errSettingsUncertain
	}
	return zero, errors.New("receiver identity or settings could not be verified")
}

// Never print a peer-provided status message. A lost reply is not evidence
// of a rejected edit. Only a new read can resolve an ambiguous result.
func settingsFailure(err error, writing bool) error {
	switch status.Code(err) {
	case codes.Unimplemented:
		return errors.New("unsupported · update GoSync on the receiver")
	case codes.PermissionDenied:
		return errors.New("access refused · ask the receiver owner for a settings grant")
	case codes.Unauthenticated:
		return errors.New("receiver identity could not be verified")
	case codes.Aborted:
		return errors.New("settings changed · refresh and review your edit again")
	case codes.InvalidArgument, codes.FailedPrecondition:
		return errors.New("rejected · check the folder, label or receiving policy")
	}
	if writing {
		return errSettingsUncertain
	}
	return errSettingsOffline
}

func readSettings(req dm.SettingsRequest, reply *pb.PeerSettingsReply) (dm.PeerSettings, bool) {
	var zero dm.PeerSettings
	if reply.GetReceiver() != req.Peer || !validID(reply.GetRevision()) || (req.Browse != nil) != (req.Revision == reply.Revision) ||
		!validMode(reply.Mode) || len(reply.Destinations) > maxMembers || len(reply.Inboxes) > maxMembers {
		return zero, false
	}
	out := dm.PeerSettings{Receiver: req.Peer, Revision: reply.Revision, Mode: reply.Mode, CanChangeMode: reply.CanChangeMode}
	if (req.Browse != nil) != (reply.Folder != nil) || !reply.Yolo && (reply.InboxPath != "" || reply.Folder != nil) {
		return zero, false
	}
	if reply.Yolo {
		if !reply.CanChangeMode || reply.InboxPath != "" && !validFolderPath(reply.InboxPath) {
			return zero, false
		}
		out.YOLO, out.InboxPath = true, reply.InboxPath
		if req.Browse != nil {
			out.Folder = readFolderPage(req.Browse, reply.Folder)
			if out.Folder == nil {
				return zero, false
			}
		}
	}
	seen := map[string]bool{}
	valid := func(c *pb.PeerLabel) bool {
		if !validID(c.GetId()) || !validLabel(c.Label) || seen[c.Id] {
			return false
		}
		seen[c.Id] = true
		return true
	}
	selected := false
	for _, i := range reply.Inboxes {
		if !valid(i.GetChoice()) || i.Selected && selected {
			return zero, false
		}
		selected = selected || i.Selected
		out.Inboxes = append(out.Inboxes, dm.InboxOption{ID: i.Choice.Id, Label: i.Choice.Label, Available: i.Available, Selected: i.Selected})
	}
	remaining := maxMembers
	for _, d := range reply.Destinations {
		if !valid(d.GetChoice()) || len(d.Rules) > remaining || !d.CanRename && len(d.Rules) == 0 {
			return zero, false
		}
		e := dm.EditableDestination{ID: d.Choice.Id, Label: d.Choice.Label, Rename: d.CanRename}
		senders := map[string]bool{}
		for _, r := range d.Rules {
			if !validID(r.GetSender()) || r.Destination != e.ID || senders[r.Sender] || r.Sender == req.Peer {
				return zero, false
			}
			senders[r.Sender] = true
			e.Senders = append(e.Senders, dm.SenderPermission{Device: r.Sender, Allowed: r.Allowed})
		}
		remaining -= len(d.Rules)
		out.Destinations = append(out.Destinations, e)
	}
	return out, confirmsEdit(out, req.Edit)
}

func confirmsEdit(out dm.PeerSettings, edit *dm.PeerEdit) bool {
	if edit == nil {
		return true
	}
	switch edit.Kind {
	case "mode":
		return out.CanChangeMode && out.Mode == edit.Value
	case "folder", "mkdir":
		return out.YOLO && out.InboxPath == edit.Value
	case "inbox":
		return slices.ContainsFunc(out.Inboxes, func(i dm.InboxOption) bool { return i.ID == edit.ID && i.Selected })
	case "rename", "allow", "revoke":
		for _, d := range out.Destinations {
			if d.ID != edit.ID {
				continue
			}
			if edit.Kind == "rename" {
				return d.Rename && d.Label == edit.Value
			}
			return slices.ContainsFunc(d.Senders, func(s dm.SenderPermission) bool { return s.Device == edit.Value && s.Allowed == (edit.Kind == "allow") })
		}
	}
	return false
}
