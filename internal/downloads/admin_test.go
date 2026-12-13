package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/autolan"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/testfs"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func adminFixture(t *testing.T) (*Manager, context.Context, string) {
	t.Helper()
	cfg := testConfig(t)
	cfg.Lifetime = peerprofile.NewLifetime(false, nil)
	ctx, id := testSender(t, "controller")
	return openTest(t, cfg), ctx, id
}

func localAdmin(t *testing.T, m *Manager, q dm.AdminRequest) dm.AdminBook {
	t.Helper()
	out, err := m.Admin(t.Context(), q)
	if err != nil {
		t.Fatal(q.Action, err)
	}
	return out
}

func remoteEdit(t *testing.T, m *Manager, ctx context.Context, rev string, edit *dm.PeerEdit, want codes.Code) *pb.PeerSettingsReply {
	t.Helper()
	req := dm.SettingsRequest{Peer: m.cfg.Device.ID, Revision: rev, Edit: edit}
	q, err := settingsWireRequest(req)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (&service{host: m}).PeerSettings(ctx, q)
	if status.Code(err) != want {
		t.Fatalf("expected %v, got %v", want, err)
	}
	if want == codes.OK {
		if _, ok := readSettings(req, result); !ok {
			t.Fatal("invalid acknowledgement")
		}
	} else if result != nil {
		t.Fatal("returned private settings on failure")
	}
	return result
}

func TestDelegatedSettingsAuthorization(t *testing.T) {
	m, ctx, id := adminFixture(t)
	_, sender := testSender(t, "sender")
	existing := editBook(t, m, dm.DestinationRequest{Action: "add", Path: t.TempDir(), Label: "Private", Senders: []string{id}}).Entries[0]
	remoteEdit(t, m, t.Context(), "", nil, codes.Unauthenticated)
	remoteEdit(t, m, ctx, "", nil, codes.PermissionDenied)
	grant := dm.AdminRequest{Action: "grant", Grant: dm.AdminGrant{Device: id}}
	localAdmin(t, m, grant)
	state := remoteEdit(t, m, ctx, "", nil, codes.OK)
	if len(state.Inboxes)+len(state.Destinations) != 0 || state.CanChangeMode {
		t.Fatal("read grant leaked other scopes")
	}
	other, _ := testSender(t, "other")
	remoteEdit(t, m, other, "", nil, codes.PermissionDenied)
	change := &dm.PeerEdit{Kind: "mode", Value: "manual"}
	remoteEdit(t, m, ctx, state.Revision, change, codes.PermissionDenied)
	grant.Grant.Mode = true
	localAdmin(t, m, grant)
	remoteEdit(t, m, ctx, state.Revision, change, codes.Aborted)
	state = remoteEdit(t, m, ctx, "", nil, codes.OK)
	remoteEdit(t, m, ctx, state.Revision, &dm.PeerEdit{Kind: "allow", ID: existing.ID, Value: sender}, codes.PermissionDenied)
	state = remoteEdit(t, m, ctx, state.Revision, change, codes.OK)
	if state.Mode != "manual" || m.current().Mode != "manual" {
		t.Fatal("receiver mode not applied")
	}
	localAdmin(t, m, dm.AdminRequest{Action: "revoke", ID: id})
	remoteEdit(t, m, ctx, "", nil, codes.PermissionDenied)
	remoteEdit(t, m, ctx, state.Revision, change, codes.PermissionDenied)
	if !m.current().Entries[0].permits(id) {
		t.Fatal("administration incorrectly changed ordinary send rights")
	}
}

func TestDelegatedSettingsInboxPinAndScope(t *testing.T) {
	m, ctx, id := adminFixture(t)
	sender := fingerprint([]byte("studio"))
	dst := t.TempDir()
	entry := editBook(t, m, dm.DestinationRequest{Action: "add", Path: dst, Label: "Series", ShowPath: true}).Entries[0]
	choice := t.TempDir()
	// Exercise the supplied spelling (including /var on macOS), but check
	// persistence against the physical path the receiver pins.
	wantFolder := testfs.RealDir(t, choice)
	inbox := localAdmin(t, m, dm.AdminRequest{Action: "inbox-add", Label: "Incoming", Path: choice}).Inboxes[0]
	for _, q := range []dm.AdminRequest{
		{Action: "grant", Grant: dm.AdminGrant{Device: id, Inboxes: []string{entry.ID}}},
		{Action: "grant", Grant: dm.AdminGrant{Device: id, Access: []dm.SenderPair{{Destination: entry.ID, Sender: id}}}},
		{Action: "inbox-add", Path: dst, Label: "Bypass"},
		{Action: "inbox-add", Path: filepath.Dir(dst), Label: "Parent"},
		{Action: "inbox-add", Path: filepath.Join(choice, "missing"), Label: "Missing"},
		{Action: "inbox-add", Path: m.cfg.StateDir, Label: "Private"},
	} {
		if _, err := m.Admin(t.Context(), q); err == nil {
			t.Fatalf("allowed unsafe %s", q.Action)
		}
	}
	if _, err := m.Destinations(t.Context(), dm.DestinationRequest{Action: "add", Label: "Also inbox", Path: choice}); err == nil {
		t.Fatal("created a named folder over an approved inbox")
	}
	g := dm.AdminGrant{Device: id, Inboxes: []string{inbox.ID}, Rename: []string{entry.ID}, Access: []dm.SenderPair{{Destination: entry.ID, Sender: sender}}}
	localAdmin(t, m, dm.AdminRequest{Action: "grant", Grant: g})
	state := remoteEdit(t, m, ctx, "", nil, codes.OK)
	raw, _ := json.Marshal(state)
	for _, secret := range []string{dst, choice, id, m.cfg.StateDir, "path", "key"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("sensitive information in projection", secret)
		}
	}
	if len(state.Inboxes) != 1 || len(state.Destinations) != 1 || len(state.Destinations[0].Rules) != 1 {
		t.Fatal("incorrectly scoped projection")
	}
	if m.current().Entries[0].permits(id) {
		t.Fatal("administrator gained send access")
	}
	remoteEdit(t, m, ctx, state.Revision, &dm.PeerEdit{Kind: "allow", ID: entry.ID, Value: id}, codes.PermissionDenied)
	remoteEdit(t, m, ctx, state.Revision, &dm.PeerEdit{Kind: "inbox", ID: entry.ID}, codes.PermissionDenied)
	state = remoteEdit(t, m, ctx, state.Revision, &dm.PeerEdit{Kind: "rename", ID: entry.ID, Value: "Archive"}, codes.OK)
	state = remoteEdit(t, m, ctx, state.Revision, &dm.PeerEdit{Kind: "allow", ID: entry.ID, Value: sender}, codes.OK)
	if !m.current().Entries[0].permits(sender) {
		t.Fatal("sender grant not applied")
	}
	state = remoteEdit(t, m, ctx, state.Revision, &dm.PeerEdit{Kind: "revoke", ID: entry.ID, Value: sender}, codes.OK)
	if m.current().Entries[0].permits(sender) {
		t.Fatal("sender access not revoked")
	}
	choose := &dm.PeerEdit{Kind: "inbox", ID: inbox.ID}
	old := choice + "-disconnected"
	t.Cleanup(func() { os.Remove(old) })
	if err := os.Rename(choice, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(choice, 0700); err != nil {
		t.Fatal(err)
	}
	remoteEdit(t, m, ctx, state.Revision, choose, codes.FailedPrecondition)
	if m.current().Inbox.Folder == wantFolder || remoteEdit(t, m, ctx, "", nil, codes.OK).Inboxes[0].Available {
		t.Fatal("adopted replacement directory")
	}
	if err := os.Remove(choice); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(old, choice); err != nil {
		t.Fatal(err)
	}
	state = remoteEdit(t, m, ctx, state.Revision, choose, codes.OK)
	applied := m.current().Inbox
	if applied.Folder != wantFolder || applied.Volume == (diskID{}) {
		t.Fatalf("applied inbox %q, want a pinned %q", applied.Folder, wantFolder)
	}
	cfg := m.cfg
	m.Close()
	m = openTest(t, cfg)
	remoteEdit(t, m, ctx, state.Revision, choose, codes.Aborted)
	state = remoteEdit(t, m, ctx, "", nil, codes.OK)
	if state.Destinations[0].Choice.Label != "Archive" || !state.Inboxes[0].Selected || m.current().Inbox != applied {
		t.Fatalf("after restart got label %q, inbox selected %t, pin unchanged %t",
			state.Destinations[0].Choice.Label, state.Inboxes[0].Selected, m.current().Inbox == applied)
	}
	localAdmin(t, m, dm.AdminRequest{Action: "inbox-remove", ID: inbox.ID})
	editBook(t, m, dm.DestinationRequest{Action: "remove", ID: entry.ID})
	state = remoteEdit(t, m, ctx, "", nil, codes.OK)
	if len(state.Inboxes)+len(state.Destinations) != 0 || m.current().Inbox != applied {
		t.Fatal("removal did not prune grants or changed applied settings")
	}
}

func TestDelegatedSettingsConcurrentRevisionAndInvalidPayloads(t *testing.T) {
	m, ctx, id := adminFixture(t)
	localAdmin(t, m, dm.AdminRequest{Action: "grant", Grant: dm.AdminGrant{Device: id, Mode: true}})
	state := remoteEdit(t, m, ctx, "", nil, codes.OK)
	host := service{host: m}
	for _, q := range []*pb.PeerSettingsRequest{
		nil, {Receiver: id}, {Receiver: m.cfg.Device.ID, Revision: state.Revision},
		{Receiver: m.cfg.Device.ID, Revision: state.Revision, Edit: &pb.PeerSettingsRequest_Mode{Mode: "service"}},
		{Receiver: m.cfg.Device.ID, Revision: state.Revision, Edit: &pb.PeerSettingsRequest_Inbox{Inbox: "/tmp"}},
		{Receiver: m.cfg.Device.ID, Revision: state.Revision, Edit: &pb.PeerSettingsRequest_Rename{Rename: &pb.PeerLabel{Label: "invalid/label"}}},
		{Receiver: m.cfg.Device.ID, Edit: &pb.PeerSettingsRequest_Mode{Mode: "off"}},
	} {
		if _, err := host.PeerSettings(ctx, q); err == nil {
			t.Fatal("invalid request accepted")
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	remoteEdit(t, m, canceled, state.Revision, &dm.PeerEdit{Kind: "mode", Value: "manual"}, codes.Unknown)
	if m.current().Mode != "automatic" {
		t.Fatal("invalid edit changed mode")
	}
	var wg sync.WaitGroup
	results := make(chan codes.Code, 2)
	for _, mode := range []string{"off", "manual"} {
		wg.Go(func() {
			_, err := host.PeerSettings(ctx, &pb.PeerSettingsRequest{Receiver: m.cfg.Device.ID, Revision: state.Revision, Edit: &pb.PeerSettingsRequest_Mode{Mode: mode}})
			results <- status.Code(err)
		})
	}
	wg.Wait()
	a, b := <-results, <-results
	if !(a == codes.OK && b == codes.Aborted || a == codes.Aborted && b == codes.OK) {
		t.Fatal(a, b)
	}
	state = remoteEdit(t, m, ctx, "", nil, codes.OK)
	editBook(t, m, dm.DestinationRequest{Action: "mode", Mode: "automatic"})
	remoteEdit(t, m, ctx, state.Revision, &dm.PeerEdit{Kind: "mode", Value: "manual"}, codes.Aborted)
	if _, err := m.PeerSettings(t.Context(), dm.SettingsRequest{Peer: id}); !errors.Is(err, errSettingsOffline) {
		t.Fatal("offline read", err)
	}
}

func TestSettingsAuthenticationBoundaries(t *testing.T) {
	ctx, id := testSender(t, "admin")
	p, _ := peer.FromContext(ctx)
	call := credentials.NewContextWithRequestInfo(ctx, credentials.RequestInfo{AuthInfo: p.AuthInfo})
	if _, err := settingsPin(id).GetRequestMetadata(call); err != nil {
		t.Fatal(err)
	}
	if _, err := settingsPin("different peer").GetRequestMetadata(call); err == nil {
		t.Fatal("wrote to a new identity")
	}
	// These are inert configuration values. No open network is started.
	for _, cfg := range []Config{
		{Lifetime: peerprofile.NewLifetime(false, nil), Private: true},
		{Lifetime: peerprofile.NewLifetime(false, nil), LAN: &autolan.Network{}},
		{Lifetime: peerprofile.NewLifetime(true, nil)},
		{},
	} {
		cfg.Device.ID = fingerprint([]byte("receiver"))
		m := &Manager{cfg: cfg}
		if m.canDelegate() {
			t.Fatal("delegation on unsafe host")
		}
		if _, err := m.Admin(t.Context(), dm.AdminRequest{Action: "grant", Grant: dm.AdminGrant{Device: id}}); err == nil {
			t.Fatal("unsafe grant persisted")
		}
		remoteEdit(t, m, ctx, "", nil, codes.PermissionDenied)
	}
	if err := settingsFailure(status.Error(codes.Unavailable, "private message"), true); !errors.Is(err, errSettingsUncertain) {
		t.Fatal(err)
	}
}

func TestReceiverAdminManagedDestinationsStayLocal(t *testing.T) {
	cfg := testConfig(t)
	cfg.Lifetime = peerprofile.NewLifetime(false, nil)
	cfg.Destinations = "Library=" + t.TempDir()
	cfg.Origins = "*"
	m := openTest(t, cfg)
	ctx, id := testSender(t, "admin")
	d := m.current().Entries[0].ID
	for _, g := range []dm.AdminGrant{
		{Device: id, Rename: []string{d}},
		{Device: id, Access: []dm.SenderPair{{Destination: d, Sender: fingerprint([]byte("other"))}}},
	} {
		if _, err := m.Admin(t.Context(), dm.AdminRequest{Action: "grant", Grant: g}); err == nil {
			t.Fatal("editable service configuration")
		}
	}
	localAdmin(t, m, dm.AdminRequest{Action: "grant", Grant: dm.AdminGrant{Device: id, Mode: true}})
	result := remoteEdit(t, m, ctx, "", nil, codes.OK)
	if len(result.Destinations) != 0 {
		t.Fatal("service config disclosed")
	}
	remoteEdit(t, m, ctx, result.Revision, &dm.PeerEdit{Kind: "rename", ID: d, Value: "New"}, codes.PermissionDenied)
}

func TestPeerSettingsRequireExactAcknowledgement(t *testing.T) {
	receiver := fingerprint([]byte("receiver"))
	rev := newSettingsRevision()
	q := dm.SettingsRequest{Peer: receiver, Revision: rev, Edit: &dm.PeerEdit{Kind: "mode", Value: "manual"}}
	id := fingerprint([]byte("inbox"))
	alias := &pb.PeerInbox{Choice: &pb.PeerLabel{Id: id, Label: "Approved"}, Selected: true}
	for _, ack := range []*pb.PeerSettingsReply{
		nil,
		{Receiver: receiver, Revision: rev, Mode: "manual", CanChangeMode: true},
		{Receiver: receiver, Revision: newSettingsRevision(), Mode: "off", CanChangeMode: true},
		{Receiver: receiver, Revision: newSettingsRevision(), Mode: "manual"},
		{Receiver: id, Revision: newSettingsRevision(), Mode: "manual", CanChangeMode: true},
		{Receiver: receiver, Revision: newSettingsRevision(), Mode: "manual", CanChangeMode: true, Inboxes: []*pb.PeerInbox{nil}},
		{Receiver: receiver, Revision: newSettingsRevision(), Mode: "manual", CanChangeMode: true, Inboxes: []*pb.PeerInbox{alias, alias}},
		{Receiver: receiver, Revision: newSettingsRevision(), Mode: "manual", CanChangeMode: true, Destinations: []*pb.PeerDestination{{Choice: &pb.PeerLabel{Id: id, Label: "/private"}}}},
	} {
		if _, ok := readSettings(q, ack); ok {
			t.Fatal("invalid confirmation accepted")
		}
	}
	if _, ok := readSettings(q, &pb.PeerSettingsReply{Receiver: receiver, Revision: newSettingsRevision(), Mode: "manual", CanChangeMode: true}); !ok {
		t.Fatal("properly authenticated change should pass")
	}
}
