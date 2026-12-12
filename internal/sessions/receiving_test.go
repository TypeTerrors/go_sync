package sessions

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func automaticDevice(t *testing.T, name string) *testDevice {
	t.Helper()
	d := newDevice(t, name)
	d.cfg.ReceiveMode = "automatic"
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d.cfg.ReceiveFolder = filepath.Join(parent, "Incoming")
	d.restart(t)
	return d
}

func receivedAt(t *testing.T, d *testDevice, id string) string {
	t.Helper()
	waitFor(t, "automatic destination", []*testDevice{d}, func() bool { return sessionOf(d.m, id).Folder != "" })
	return sessionOf(d.m, id).Folder
}

func TestAutomaticReceiveGrowingRestartCancelAndForward(t *testing.T) {
	a, b, c := newDevice(t, "source"), automaticDevice(t, "receiver-b"), automaticDevice(t, "receiver-c")
	source := t.TempDir()
	first := bytes.Repeat([]byte("download-prefix\n"), 8192)
	writeFile(t, source, "growing.bin", first)
	s := createFor(t, a, source, b, c)
	rootB, rootC := receivedAt(t, b, s.ID), receivedAt(t, c, s.ID)
	for _, pair := range [][2]string{{rootB, b.cfg.ReceiveFolder}, {rootC, c.cfg.ReceiveFolder}} {
		if filepath.Dir(pair[0]) != pair[1] {
			t.Fatalf("destination escaped inbox: %q", pair[0])
		}
	}
	waitFor(t, "both unattended receivers get growing prefix", []*testDevice{a, b, c}, func() bool {
		return sameFile(rootB, "growing.bin", first) && sameFile(rootC, "growing.bin", first)
	})
	if err := b.m.Cancel(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	final := append(append([]byte{}, first...), bytes.Repeat([]byte("download-suffix\n"), 8192)...)
	writeFile(t, source, "growing.bin", final)
	b.restart(t)
	waitFor(t, "other receiver continues after local cancel", []*testDevice{a, c}, func() bool { return sameFile(rootC, "growing.bin", final) })
	if got := sessionOf(b.m, s.ID); got.State != "canceled" || got.Folder != rootB || !sameFile(rootB, "growing.bin", first) {
		t.Fatalf("repeated offer or restart undid receiver cancellation: %+v", got)
	}
	if err := b.m.Resume(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "explicit resume retains automatic destination", []*testDevice{b}, func() bool { return sameFile(rootB, "growing.bin", final) })
	if err := a.m.Finish(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "all automatic receipts verified", []*testDevice{a, b, c}, func() bool {
		return sessionOf(a.m, s.ID).State == "complete" && sessionOf(b.m, s.ID).State == "complete" && sessionOf(c.m, s.ID).State == "complete"
	})
	// A completed incoming child is a valid new source. The inbox remains
	// available for unrelated incoming siblings, without recursively watching it.
	forward := createFor(t, b, rootB, c)
	forwardRoot := receivedAt(t, c, forward.ID)
	if forwardRoot == rootC {
		t.Fatal("a new session reused an earlier receiver folder")
	}
	waitFor(t, "completed received folder can be forwarded", []*testDevice{b, c}, func() bool { return sameFile(forwardRoot, "growing.bin", final) })
	other := t.TempDir()
	writeFile(t, other, "another.bin", []byte("sibling transfer"))
	next := createFor(t, a, other, b)
	nextRoot := receivedAt(t, b, next.ID)
	waitFor(t, "forwarding child does not block incoming siblings", []*testDevice{a, b}, func() bool { return sameFile(nextRoot, "another.bin", []byte("sibling transfer")) })
	if sessionOf(b.m, s.ID).Folder != rootB || !sameFile(rootB, "growing.bin", final) {
		t.Fatal("forwarding changed completed history or contents")
	}
}

func TestAutomaticReceiveUpgradesPendingButPreservesDeclinedOffers(t *testing.T) {
	a, b := newDevice(t, "source"), newDevice(t, "receiver")
	source, declinedSource := t.TempDir(), t.TempDir()
	writeFile(t, source, "file", []byte("no receiver visit"))
	pending := createFor(t, a, source, b)
	declined := createFor(t, a, declinedSource, b)
	waitFor(t, "manual offers are pending", []*testDevice{b}, func() bool {
		return sessionOf(b.m, pending.ID).State == "offered" && sessionOf(b.m, declined.ID).State == "offered"
	})
	if err := b.m.Cancel(context.Background(), declined.ID); err != nil {
		t.Fatal(err)
	}
	b.cfg.ReceiveMode, b.cfg.ReceiveFolder = "automatic", filepath.Join(t.TempDir(), "Incoming")
	b.restart(t)
	root := receivedAt(t, b, pending.ID)
	waitFor(t, "pending offer follows current automatic policy", []*testDevice{a, b}, func() bool { return sameFile(root, "file", []byte("no receiver visit")) })
	if got := sessionOf(b.m, declined.ID); got.State != "canceled" || got.Folder != "" {
		t.Fatal("upgrade reactivated a declined offer", got)
	}
	entries, err := os.ReadDir(b.cfg.ReceiveFolder)
	if err != nil || len(entries) != 1 {
		t.Fatalf("unexpected automatic allocations: %v %v", entries, err)
	}
}

func TestAutomaticReservationSurvivesStartFailureAndRestart(t *testing.T) {
	a, b := newDevice(t, "source"), automaticDevice(t, "receiver")
	engines := filepath.Join(b.cfg.StateDir, "engines")
	if err := os.WriteFile(engines, []byte("temporary storage obstruction"), 0600); err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	writeFile(t, source, "file", []byte("recovered without receiver controls"))
	s := createFor(t, a, source, b)
	root := receivedAt(t, b, s.ID)
	waitFor(t, "engine start failure is visible", []*testDevice{b}, func() bool { return sessionOf(b.m, s.ID).State == "attention" })
	b.stop()
	// Simulate the durable destination reservation surviving a crash before
	// mkdir. No data/history existed; the next offer must recreate this path.
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	b.restart(t)
	if err := os.Remove(engines); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "automatic retry recovers reserved path after restart", []*testDevice{a, b}, func() bool {
		return sessionOf(b.m, s.ID).Folder == root && sameFile(root, "file", []byte("recovered without receiver controls"))
	})
	entries, err := os.ReadDir(b.cfg.ReceiveFolder)
	if err != nil || len(entries) != 1 {
		t.Fatalf("retry allocated another destination: %v %v", entries, err)
	}
	if err := a.m.Finish(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "recovered automatic session completes", []*testDevice{a, b}, func() bool { return sessionOf(a.m, s.ID).State == "complete" })
}

func TestAutomaticInboxCapabilityAndUnavailableConfig(t *testing.T) {
	a, b := newDevice(t, "source"), automaticDevice(t, "receiver")
	peerInfo, err := a.m.AddPeer(context.Background(), b.listener.Addr().String())
	if err != nil || peerInfo.ReceiveMode != "automatic" || peerInfo.ReceiveFolder != "Incoming" || peerInfo.ReceiveError != "" {
		t.Fatalf("incorrect public capability: %+v %v", peerInfo, err)
	}
	raw, _ := json.Marshal(b.m.deviceMessage())
	if strings.Contains(string(raw), b.cfg.ReceiveFolder) || b.m.Snapshot().Receiving.Folder != b.cfg.ReceiveFolder {
		t.Fatal("private receive path leaked publicly or missing locally")
	}
	for _, folder := range []string{b.cfg.StateDir, filepath.Dir(b.cfg.StateDir)} {
		b.cfg.ReceiveFolder = folder
		b.restart(t)
		cfg := b.m.Snapshot().Receiving
		device := b.m.deviceMessage()
		if cfg.Error == "" || device.ReceiveError == "" || device.ReceiveMode != "automatic" {
			t.Fatalf("unusable inbox was advertised ready: %+v %+v", cfg, device)
		}
		if strings.Contains(device.ReceiveError, folder) {
			t.Fatal("public receiving error revealed a private path")
		}
		newSource := filepath.Join(t.TempDir(), "must-not-be-created")
		if _, err := a.m.Create(context.Background(), CreateRequest{Folder: newSource, Peers: []string{peerInfo.ID}}); err == nil {
			t.Fatal("sender used stale ready capability")
		}
		if _, err := os.Stat(newSource); !os.IsNotExist(err) {
			t.Fatal("failed source preflight created its folder")
		}
	}
	b.cfg.ReceiveMode = "off"
	b.restart(t)
	if _, err := a.m.Create(context.Background(), CreateRequest{Folder: t.TempDir(), Peers: []string{peerInfo.ID}}); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("off receiver accepted fresh creation: %v", err)
	}
}

func TestAutomaticUninitializedDestinationStaysProtectedOnRestartAndResume(t *testing.T) {
	a, b := newDevice(t, "source"), automaticDevice(t, "receiver")
	engines := filepath.Join(b.cfg.StateDir, "engines")
	if err := os.WriteFile(engines, []byte("temporary obstruction"), 0600); err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	writeFile(t, source, "sentinel", []byte("remote replacement"))
	s := createFor(t, a, source, b)
	destination := receivedAt(t, b, s.ID)
	waitFor(t, "destination reserved but engine not initialized", []*testDevice{b}, func() bool {
		return sessionOf(b.m, s.ID).State == "attention"
	})
	a.stop()
	b.stop()
	if err := os.Remove(engines); err != nil {
		t.Fatal(err)
	}
	writeFile(t, destination, "sentinel", []byte("unrelated local contents"))
	b.restart(t)
	assertProtected := func() {
		t.Helper()
		b.m.mu.Lock()
		r := b.m.jobs[s.ID]
		running, origin := r.running, r.saved.Origin
		b.m.mu.Unlock()
		if running || origin != "" || !sameFile(destination, "sentinel", []byte("unrelated local contents")) {
			t.Fatal("uninitialized destination adopted unrelated contents")
		}
	}
	assertProtected()
	if err := b.m.Resume(context.Background(), s.ID); err == nil || !strings.Contains(err.Error(), "unrelated files") {
		t.Fatalf("resume bypassed exclusive destination validation: %v", err)
	}
	assertProtected()
	if err := os.Remove(filepath.Join(destination, "sentinel")); err != nil {
		t.Fatal(err)
	}
	a.restart(t)
	waitFor(t, "safe retry recovers after unrelated file is removed", []*testDevice{a, b}, func() bool {
		return sameFile(destination, "sentinel", []byte("remote replacement"))
	})
}

func TestAutomaticRejectsInvalidFolderLabelsBeforeAllocating(t *testing.T) {
	a, b := newDevice(t, "source"), automaticDevice(t, "receiver")
	ctx := peer.NewContext(context.Background(), &peer.Peer{Addr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 12345}})
	service := &peerService{manager: b.m}
	id, _ := randomHex(16)
	token, _ := randomHex(32)
	for _, label := range []string{strings.Repeat("/", 257), "line\nbreak", string([]byte{0xff}), "\x00hidden"} {
		offer := &pb.SessionOffer{Id: id, Capability: token, Label: "download", SourceFolderLabel: label, Source: a.m.deviceMessage()}
		if _, err := service.Offer(ctx, offer); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("invalid label accepted: %q %v", label, err)
		}
	}
	if len(b.m.Snapshot().Sessions) != 0 {
		t.Fatal("invalid label created a record")
	}
	if _, err := os.Stat(b.cfg.ReceiveFolder); !os.IsNotExist(err) {
		t.Fatal("invalid label created the inbox")
	}
}

func TestAutomaticOfferConfinesNamesAndConcurrentRetries(t *testing.T) {
	a, b := newDevice(t, "source"), automaticDevice(t, "receiver")
	if err := os.MkdirAll(b.cfg.ReceiveFolder, 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, b.cfg.ReceiveFolder, "keep.txt", []byte("unrelated inbox contents"))
	id, _ := randomHex(16)
	token, _ := randomHex(32)
	offer := &pb.SessionOffer{Id: id, Capability: token, Label: "../../do-not-use-as-a-path", SourceFolderLabel: "../..\\outside/../../evil", Source: a.m.deviceMessage()}
	ctx := peer.NewContext(context.Background(), &peer.Peer{Addr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 12345}})
	service := &peerService{manager: b.m}
	var wg sync.WaitGroup
	errors := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := service.Offer(ctx, offer); errors <- err }()
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	folder := sessionOf(b.m, id).Folder
	entries, err := os.ReadDir(b.cfg.ReceiveFolder)
	if err != nil || len(entries) != 2 || filepath.Dir(folder) != b.cfg.ReceiveFolder || !sameFile(b.cfg.ReceiveFolder, "keep.txt", []byte("unrelated inbox contents")) {
		t.Fatalf("unsafe or repeated allocation: folder=%q entries=%v error=%v", folder, entries, err)
	}
	// Ordinary offer retries must not wait for an active worker's operation
	// lock, which can legitimately be held for an entire growing-file transfer.
	b.m.mu.Lock()
	r := b.m.jobs[id]
	b.m.mu.Unlock()
	r.op.Lock()
	returned := make(chan error, 1)
	go func() { _, err := service.Offer(ctx, offer); returned <- err }()
	select {
	case err := <-returned:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(time.Second):
		t.Error("retry blocked on the active transfer operation")
	}
	r.op.Unlock()
	if err := b.m.Cancel(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Offer(ctx, offer); err != nil {
		t.Fatal(err)
	}
	if sessionOf(b.m, id).State != "canceled" {
		t.Fatal("offer undid cancellation")
	}
	b.cfg.ReceiveMode = "off"
	b.restart(t)
	offer.Id, _ = randomHex(16)
	if _, err := (&peerService{manager: b.m}).Offer(ctx, offer); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("off receiver did not reject offer: %v", err)
	}
}

func TestInboxIntroducedByUpgradeDoesNotStopExistingSource(t *testing.T) {
	a, b := newDevice(t, "source"), automaticDevice(t, "receiver")
	source := t.TempDir()
	s := createFor(t, a, source, b)
	target := receivedAt(t, b, s.ID)
	a.cfg.ReceiveMode, a.cfg.ReceiveFolder = "automatic", filepath.Join(source, "Incoming")
	a.restart(t)
	if a.m.Snapshot().Receiving.Error == "" {
		t.Fatal("overlap not reported")
	}
	writeFile(t, source, "still-watching", []byte("existing source survives"))
	waitFor(t, "existing source survives unusable default inbox", []*testDevice{a, b}, func() bool {
		return sameFile(target, "still-watching", []byte("existing source survives"))
	})
	if _, err := os.Stat(a.cfg.ReceiveFolder); !os.IsNotExist(err) {
		t.Fatal("unusable inbox was created inside source")
	}
}

func TestTemporaryPeerRejectsFolderOffersUntilPromotion(t *testing.T) {
	a, b := newDevice(t, "source"), automaticDevice(t, "receiver")
	b.cfg.SuspendReceivers = true
	b.restart(t)
	ctx := peer.NewContext(context.Background(), &peer.Peer{Addr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 12345}})
	id, _ := randomHex(16)
	token, _ := randomHex(32)
	offer := &pb.SessionOffer{Id: id, Capability: token, Label: "download", Source: a.m.deviceMessage()}
	service := &peerService{manager: b.m}
	info := b.m.deviceMessage()
	if info.ReceiveMode != "off" || info.ReceiveFolder != "" {
		t.Fatal("advertised incoming folders")
	}
	if _, err := service.Offer(ctx, offer); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("unexpected admission %v", err)
	}
	if _, err := os.Stat(b.cfg.ReceiveFolder); !os.IsNotExist(err) {
		t.Fatal("created an inbox")
	}
	b.m.StartReceivers()
	if b.m.deviceMessage().ReceiveMode != "automatic" {
		t.Fatal("did not restore saved policy")
	}
	if _, err := service.Offer(ctx, offer); err != nil {
		t.Fatal(err)
	}
	if len(b.m.Snapshot().Sessions) != 1 {
		t.Fatal("no session after promotion")
	}
	b.restart(t)
	if len(b.m.Snapshot().Sessions) != 0 {
		t.Fatal("old receiver resumed with temporary peer")
	}
	if _, err := (&peerService{manager: b.m}).Offer(ctx, offer); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("repeated offer %v", err)
	}
	b.m.StartReceivers()
	if len(b.m.Snapshot().Sessions) != 1 {
		t.Fatal("lost dormant session")
	}
}
