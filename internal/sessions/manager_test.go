package sessions

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type testDevice struct {
	m        *Manager
	server   *grpc.Server
	listener net.Listener
	cfg      Config
}

func newDevice(t *testing.T, name string) *testDevice {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{StateDir: filepath.Join(t.TempDir(), "state"), Name: name, Port: listener.Addr().(*net.TCPAddr).Port, Interval: 30 * time.Millisecond, DialOptions: []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}, Insecure: true}
	d := &testDevice{listener: listener, cfg: cfg}
	d.start(t)
	t.Cleanup(func() { d.stop() })
	return d
}
func (d *testDevice) start(t *testing.T) {
	t.Helper()
	var err error
	d.m, err = New(context.Background(), d.cfg)
	if err != nil {
		t.Fatal(err)
	}
	d.server = grpc.NewServer()
	d.m.Register(d.server)
	go d.server.Serve(d.listener)
}
func (d *testDevice) stop() {
	if d.server != nil {
		d.server.Stop()
		d.server = nil
	}
	// A restart may race Serve registering its listener with grpc.Server.
	// Close our owned listener explicitly even when Stop ran before Serve.
	if d.listener != nil {
		_ = d.listener.Close()
	}
	if d.m != nil {
		_ = d.m.Close()
	}
}
func (d *testDevice) restart(t *testing.T) {
	t.Helper()
	d.stop()
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", d.cfg.Port))
	if err != nil {
		t.Fatal(err)
	}
	d.listener = listener
	d.start(t)
}
func sessionOf(m *Manager, id string) Session {
	for _, s := range m.Snapshot().Sessions {
		if s.ID == id {
			return s
		}
	}
	return Session{}
}
func waitFor(t *testing.T, description string, devices []*testDevice, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	for _, d := range devices {
		t.Logf("%s: %+v", d.cfg.Name, d.m.Snapshot().Sessions)
	}
	t.Fatalf("timed out: %s", description)
}
func createFor(t *testing.T, source *testDevice, root string, receivers ...*testDevice) Session {
	t.Helper()
	request := CreateRequest{Folder: root, Label: "Download"}
	for _, receiver := range receivers {
		p, err := source.m.AddPeer(context.Background(), receiver.listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		request.Peers = append(request.Peers, p.ID)
	}
	s, err := source.m.Create(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func acceptAt(t *testing.T, receiver *testDevice, id, root string) {
	t.Helper()
	waitFor(t, "incoming offer", []*testDevice{receiver}, func() bool { return sessionOf(receiver.m, id).State == "offered" })
	if _, err := receiver.m.Accept(context.Background(), id, root); err != nil {
		t.Fatal(err)
	}
}
func writeFile(t *testing.T, root, name string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, name), data, 0644); err != nil {
		t.Fatal(err)
	}
}
func sameFile(root, name string, data []byte) bool {
	got, err := os.ReadFile(filepath.Join(root, name))
	return err == nil && bytes.Equal(got, data)
}

func TestSessionGrowingMultiReceiverFinalizationAndRestart(t *testing.T) {
	a, b, c := newDevice(t, "sender"), newDevice(t, "receiver-b"), newDevice(t, "receiver-c")
	source, destB, destC := t.TempDir(), t.TempDir(), t.TempDir()
	s := createFor(t, a, source, b, c)
	acceptAt(t, b, s.ID, destB)
	data := bytes.Repeat([]byte("incompressible-enough-for-functional-test\n"), 4096)
	writeFile(t, source, "download.part", data)
	waitFor(t, "first live snapshot", []*testDevice{a, b}, func() bool { return sameFile(destB, "download.part", data) })
	if entries, _ := os.ReadDir(destC); len(entries) != 0 {
		t.Fatal("unaccepted receiver wrote data")
	}
	if sessionOf(b.m, s.ID).State == "complete" {
		t.Fatal("idle receiver claimed completion before Finish")
	}
	// Restart an accepted receiver with its private identity and history intact.
	before := b.m.Snapshot().Device.ID
	b.restart(t)
	if b.m.Snapshot().Device.ID != before {
		t.Fatal("restart replaced device identity")
	}
	if err := a.m.Cancel(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "sender cancellation reaches receiver", []*testDevice{a, b}, func() bool { return sessionOf(b.m, s.ID).State == "interrupted" })
	if err := a.m.Resume(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	data = append(data, bytes.Repeat([]byte("appended\n"), 4096)...)
	writeFile(t, source, "download.part", data)
	waitFor(t, "resumed append", []*testDevice{a, b}, func() bool { return sameFile(destB, "download.part", data) })
	if err := a.m.Finish(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "first receipt while another receiver awaits acceptance", []*testDevice{a, b}, func() bool {
		ss := sessionOf(a.m, s.ID)
		for _, p := range ss.Participants {
			if p.Peer.ID == b.m.device.ID && p.Receipt != "" {
				return true
			}
		}
		return false
	})
	if sessionOf(b.m, s.ID).State == "complete" {
		t.Fatal("receiver retired before all participants verified")
	}
	// A source edit revokes the old generation and the receiver must remain live.
	data = append(data, []byte("changed after first receipt\n")...)
	writeFile(t, source, "download.part", data)
	waitFor(t, "finish invalidated and receiver caught up", []*testDevice{a, b}, func() bool { return sessionOf(a.m, s.ID).FinalDigest == "" && sameFile(destB, "download.part", data) })
	if err := os.Rename(filepath.Join(source, "download.part"), filepath.Join(source, "finished.bin")); err != nil {
		t.Fatal(err)
	}
	acceptAt(t, c, s.ID, destC)
	waitFor(t, "renamed download on both receivers", []*testDevice{a, b, c}, func() bool { return sameFile(destB, "finished.bin", data) && sameFile(destC, "finished.bin", data) })
	if err := a.m.Finish(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "verified completion on all devices", []*testDevice{a, b, c}, func() bool {
		return sessionOf(a.m, s.ID).State == "complete" && sessionOf(b.m, s.ID).State == "complete" && sessionOf(c.m, s.ID).State == "complete"
	})
	for _, dest := range []string{destB, destC} {
		if _, err := os.Stat(filepath.Join(dest, "download.part")); !os.IsNotExist(err) {
			t.Fatal("rename left old path")
		}
	}
	if sessionOf(a.m, s.ID).Metrics.PayloadSent == 0 || sessionOf(b.m, s.ID).Metrics.PayloadReceived == 0 {
		t.Fatal("real transfers did not record payload")
	}
	b.restart(t)
	if sessionOf(b.m, s.ID).State != "complete" {
		t.Fatal("restart lost durable completion")
	}
}

func TestReceiverLocalEditIsPreservedAndNeverOriginated(t *testing.T) {
	a, b := newDevice(t, "sender"), newDevice(t, "receiver")
	source, dest := t.TempDir(), t.TempDir()
	s := createFor(t, a, source, b)
	acceptAt(t, b, s.ID, dest)
	first := []byte("source contents\n")
	writeFile(t, source, "file", first)
	waitFor(t, "initial file", []*testDevice{a, b}, func() bool { return sameFile(dest, "file", first) })
	info, err := os.Stat(filepath.Join(dest, "file"))
	if err != nil {
		t.Fatal(err)
	}
	local := []byte("edited locally!\n")
	writeFile(t, dest, "file", local)
	if err = os.Chtimes(filepath.Join(dest, "file"), info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	next := []byte("new source data\n")
	writeFile(t, source, "file", next)
	waitFor(t, "receiver drift attention", []*testDevice{a, b}, func() bool {
		return sessionOf(b.m, s.ID).State == "attention" && strings.Contains(sessionOf(b.m, s.ID).Error, "receiver folder changed")
	})
	if !sameFile(dest, "file", local) || !sameFile(source, "file", next) {
		t.Fatal("session overwrote local edits or propagated them to source")
	}
	if err = a.m.Finish(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if sessionOf(a.m, s.ID).State == "complete" {
		t.Fatal("drifted receiver allowed false completion")
	}
}

func TestSessionScopeAndDestinationOwnership(t *testing.T) {
	a, b := newDevice(t, "sender"), newDevice(t, "receiver")
	source, dest := t.TempDir(), t.TempDir()
	s := createFor(t, a, source, b)
	waitFor(t, "offer", []*testDevice{b}, func() bool { return sessionOf(b.m, s.ID).State == "offered" })
	writeFile(t, dest, "unrelated", []byte("preserve"))
	if _, err := b.m.Accept(context.Background(), s.ID, dest); err == nil {
		t.Fatal("accepted nonempty destination")
	}
	if !sameFile(dest, "unrelated", []byte("preserve")) {
		t.Fatal("unrelated data changed")
	}
	if _, err := a.m.Create(context.Background(), CreateRequest{Folder: filepath.Join(source, "nested"), Peers: []string{b.m.device.ID}}); err == nil {
		t.Fatal("allowed overlapping session root")
	}
	conn, err := grpc.NewClient(a.listener.Addr().String(), a.cfg.DialOptions...)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := pb.NewTransferSessionServiceClient(conn)
	if _, err = client.Poll(context.Background(), &pb.SessionAccess{Id: s.ID, Member: b.m.device.ID, Capability: strings.Repeat("0", 64)}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("wrong token: %v", err)
	}
	ctx := metadata.AppendToOutgoingContext(context.Background(), "x-gosync-folder", s.ID)
	stream, err := client.ExchangeManifest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	stream.CloseSend()
	_, err = stream.Recv()
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("legacy folder scope granted session access: %v", err)
	}
	// Correct token still cannot read data until a local destination is accepted.
	a.m.mu.Lock()
	token := a.m.jobs[s.ID].saved.Capabilities[b.m.device.ID]
	a.m.mu.Unlock()
	ctx = metadata.AppendToOutgoingContext(context.Background(), "x-gosync-session", s.ID, "x-gosync-member", b.m.device.ID, "x-gosync-capability", token)
	stream, err = client.ExchangeManifest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	stream.CloseSend()
	_, err = stream.Recv()
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("unaccepted offer read source data: %v", err)
	}
	info, err := os.Stat(filepath.Join(a.cfg.StateDir, "records", s.ID+".json"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("session capability journal is not private")
	}
}

func TestStalledDataStreamDoesNotBlockCancel(t *testing.T) {
	a, b := newDevice(t, "sender"), newDevice(t, "receiver")
	s := createFor(t, a, t.TempDir(), b)
	acceptAt(t, b, s.ID, t.TempDir())
	waitFor(t, "destination acceptance", []*testDevice{a, b}, func() bool { return sessionOf(a.m, s.ID).Participants[0].Destination != "" })
	a.m.mu.Lock()
	r := a.m.jobs[s.ID]
	token := r.saved.Capabilities[b.m.device.ID]
	a.m.mu.Unlock()
	conn, err := grpc.NewClient(a.listener.Addr().String(), a.cfg.DialOptions...)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx := metadata.AppendToOutgoingContext(context.Background(), "x-gosync-session", s.ID, "x-gosync-member", b.m.device.ID, "x-gosync-capability", token)
	stream, err := pb.NewTransferSessionServiceClient(conn).ExchangeManifest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = stream.Send(&pb.ManifestBatch{}); err != nil {
		t.Fatal(err)
	}
	// Leave the request open: the data handler is intentionally blocked in Recv.
	waitFor(t, "stalled handler acquired engine", nil, func() bool {
		if r.engineMu.TryLock() {
			r.engineMu.Unlock()
			return false
		}
		return true
	})
	deadline, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err = a.m.Cancel(deadline, s.ID); err != nil {
		t.Fatalf("stalled peer blocked local cancellation: %v", err)
	}
	if _, err = stream.Recv(); err == nil {
		t.Fatal("canceled session data stream stayed open")
	}
}

func TestMissingHistoryDoesNotReplaceSourceIdentity(t *testing.T) {
	a, b := newDevice(t, "sender"), newDevice(t, "receiver")
	source := t.TempDir()
	s := createFor(t, a, source, b)
	if err := a.m.Cancel(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	a.m.mu.Lock()
	origin := a.m.jobs[s.ID].saved.Origin
	a.m.mu.Unlock()
	if err := os.RemoveAll(filepath.Join(a.cfg.StateDir, "engines", s.ID)); err != nil {
		t.Fatal(err)
	}
	if err := a.m.Resume(context.Background(), s.ID); err == nil || !strings.Contains(err.Error(), "history identity changed") {
		t.Fatalf("missing history resumed with new identity: %v", err)
	}
	a.m.mu.Lock()
	after := a.m.jobs[s.ID].saved.Origin
	a.m.mu.Unlock()
	if after != origin || sessionOf(a.m, s.ID).State != "attention" {
		t.Fatal("history loss did not preserve old identity and report attention")
	}
}

func TestExistingSourceAndChangedIgnoreCanFinish(t *testing.T) {
	a, b := newDevice(t, "sender"), newDevice(t, "receiver")
	source, dest := t.TempDir(), t.TempDir()
	writeFile(t, source, "kept", []byte("included initially"))
	s := createFor(t, a, source, b)
	acceptAt(t, b, s.ID, dest)
	waitFor(t, "existing source contents", []*testDevice{a, b}, func() bool { return sameFile(dest, "kept", []byte("included initially")) })
	writeFile(t, source, ".gosyncignore", []byte("kept\n"))
	waitFor(t, "updated ignore rules", []*testDevice{a, b}, func() bool { return sameFile(dest, ".gosyncignore", []byte("kept\n")) })
	if err := a.m.Finish(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "included manifest completion", []*testDevice{a, b}, func() bool {
		return sessionOf(a.m, s.ID).State == "complete" && sessionOf(b.m, s.ID).State == "complete"
	})
	if !sameFile(dest, "kept", []byte("included initially")) {
		t.Fatal("excluding a received file removed its data")
	}
}

func TestRejectedSelectionDoesNotCreateNestedDirectory(t *testing.T) {
	a, b := newDevice(t, "sender"), newDevice(t, "receiver")
	source := t.TempDir()
	_ = createFor(t, a, source, b)
	nested := filepath.Join(source, "must-not-be-created")
	if _, err := a.m.Create(context.Background(), CreateRequest{Folder: nested, Peers: []string{b.m.device.ID}}); err == nil {
		t.Fatal("overlapping root accepted")
	}
	if _, err := os.Stat(nested); !os.IsNotExist(err) {
		t.Fatal("rejected selection mutated the active source")
	}
	if _, err := a.m.addPeer(context.Background(), b.listener.Addr().String(), strings.Repeat("0", 32)); err == nil {
		t.Fatal("spoofed discovery identity accepted")
	}
}

func TestMetricsGenerationFollowsEngineLifetime(t *testing.T) {
	a, b := newDevice(t, "sender"), newDevice(t, "receiver")
	s := createFor(t, a, t.TempDir(), b)
	initial := sessionOf(a.m, s.ID).MetricsGeneration
	if !validHex(initial, 16) {
		t.Fatal("new engine has no valid metrics generation")
	}
	daemonPID := a.m.Snapshot().PID
	if err := a.m.Cancel(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	if sessionOf(a.m, s.ID).MetricsGeneration != initial {
		t.Fatal("cancellation changed the epoch of retained counters")
	}
	// A stopped record survives a process restart without inventing a new epoch.
	a.restart(t)
	if sessionOf(a.m, s.ID).MetricsGeneration != initial {
		t.Fatal("canceled record did not retain its persisted metrics epoch")
	}
	if err := a.m.Resume(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	resumed := sessionOf(a.m, s.ID).MetricsGeneration
	if !validHex(resumed, 16) || resumed == initial {
		t.Fatal("fresh resumed engine reused old counter epoch")
	}
	if a.m.Snapshot().PID != daemonPID {
		t.Fatal("test must exercise a reset within the same process")
	}
	// Active jobs also create a fresh epoch when the daemon reopens their engine.
	a.restart(t)
	restarted := sessionOf(a.m, s.ID).MetricsGeneration
	if !validHex(restarted, 16) || restarted == resumed {
		t.Fatal("active engine restart reused old counter epoch")
	}
}

func TestObserveDirectPeerKeepsIndependentPolicyAndIdentity(t *testing.T) {
	d := newDevice(t, "Atlas")
	peer := &pb.SessionDevice{Id: strings.Repeat("a", 32), Name: "Studio", Port: 8001, Protocol: Protocol, ReceiveMode: "manual"}
	const endpoint = "127.0.0.1:8001"
	d.m.ObservePeer("not an address", peer)
	d.m.ObservePeer(endpoint, nil)
	d.m.ObservePeer(endpoint, d.m.deviceMessage())
	peer.Protocol++
	d.m.ObservePeer(endpoint, peer)
	peer.Protocol--
	peer.ReceiveMode = "unexpected"
	d.m.ObservePeer(endpoint, peer)
	if len(d.m.Snapshot().Peers) != 0 {
		t.Fatal("accepted an invalid folder peer")
	}
	peer.ReceiveMode = "manual"
	d.m.ObservePeer(endpoint, peer)
	peer.Name = "Studio renamed"
	peer.ReceiveMode = "off"
	d.m.ObservePeer(endpoint, peer)
	s := d.m.Snapshot()
	if len(s.Peers) != 1 || s.Peers[0].ID != peer.Id || s.Peers[0].Name != peer.Name || s.Peers[0].ReceiveMode != "off" || len(s.Sessions) != 0 {
		t.Fatalf("invalid observation: %+v", s)
	}
}
