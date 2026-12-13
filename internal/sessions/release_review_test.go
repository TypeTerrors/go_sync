package sessions

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestResumeReceiverRetainsPreviouslyVerifiedCompletionReceipt(t *testing.T) {
	a, b, c := newDevice(t, "sender"), newDevice(t, "first-receiver"), newDevice(t, "late-receiver")
	source, targetB, targetC := t.TempDir(), t.TempDir(), t.TempDir()
	s := createFor(t, a, source, b, c)
	acceptAt(t, b, s.ID, targetB)
	data := []byte("verified snapshot remains after cancellation\n")
	writeFile(t, source, "download.bin", data)
	waitFor(t, "first receiver copy", []*testDevice{a, b}, func() bool { return sameFile(targetB, "download.bin", data) })
	if err := a.m.Finish(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "first receipt", []*testDevice{a, b}, func() bool {
		for _, p := range sessionOf(a.m, s.ID).Participants {
			if p.Peer.ID == b.m.device.ID && p.Receipt != "" {
				return true
			}
		}
		return false
	})
	if err := b.m.Cancel(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	acceptAt(t, c, s.ID, targetC)
	waitFor(t, "source completion while first receiver canceled", []*testDevice{a, b, c}, func() bool { return sessionOf(a.m, s.ID).State == "complete" })
	b.restart(t)
	if err := b.m.Resume(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && sessionOf(b.m, s.ID).State != "complete" {
		time.Sleep(10 * time.Millisecond)
	}
	if got := sessionOf(b.m, s.ID); got.State != "complete" {
		t.Fatalf("verified receiver could not resume completed session: state=%s error=%s digest=%s", got.State, got.Error, got.FinalDigest)
	}
	if !sameFile(targetB, "download.bin", data) {
		t.Fatal("resuming changed verified files")
	}
}

type replacedSource struct {
	pb.UnimplementedTransferSessionServiceServer
	polls atomic.Int64
}

func (s *replacedSource) Device(context.Context, *pb.Empty) (*pb.SessionDevice, error) {
	return &pb.SessionDevice{Id: strings.Repeat("9", 32), Protocol: Protocol}, nil
}
func (s *replacedSource) Poll(context.Context, *pb.SessionAccess) (*pb.SessionState, error) {
	s.polls.Add(1)
	return nil, status.Error(codes.PermissionDenied, "wrong source")
}

func TestReceiverChecksReassignedEndpointBeforeSendingCapability(t *testing.T) {
	a, b := newDevice(t, "sender"), newDevice(t, "receiver")
	s := createFor(t, a, t.TempDir(), b)
	acceptAt(t, b, s.ID, t.TempDir())
	if err := b.m.Cancel(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	if err := a.m.Cancel(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	probe := &replacedSource{}
	pb.RegisterTransferSessionServiceServer(server, probe)
	go server.Serve(listener)
	defer server.Stop()
	b.m.mu.Lock()
	b.m.jobs[s.ID].saved.Session.Source.Address = listener.Addr().String()
	b.m.mu.Unlock()
	if err = b.m.Resume(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "reassigned endpoint rejected", []*testDevice{b}, func() bool { return sessionOf(b.m, s.ID).State == "attention" })
	if got := sessionOf(b.m, s.ID); !strings.Contains(got.Error, "endpoint identity changed") {
		t.Fatalf("wrong error: %s", got.Error)
	}
	if probe.polls.Load() != 0 {
		t.Fatal("sent a session capability to a different device at a reused address")
	}
}

func TestResumeDeclinedOfferStillRequiresDestinationAcceptance(t *testing.T) {
	a, b := newDevice(t, "sender"), newDevice(t, "receiver")
	source, destination := t.TempDir(), t.TempDir()
	s := createFor(t, a, source, b)
	waitFor(t, "incoming offer", []*testDevice{b}, func() bool { return sessionOf(b.m, s.ID).State == "offered" })
	if err := b.m.Cancel(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	if err := b.m.Resume(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	if got := sessionOf(b.m, s.ID); got.State != "offered" || got.Folder != "" {
		t.Fatal("resuming an offer accepted a folder", got)
	}
	b.m.mu.Lock()
	running := b.m.jobs[s.ID].running
	b.m.mu.Unlock()
	if running {
		t.Fatal("resuming an offer started an engine before acceptance")
	}
	acceptAt(t, b, s.ID, destination)
	data := []byte("acceptance is still explicit")
	writeFile(t, source, "file", data)
	waitFor(t, "resumed offer transfers after acceptance", []*testDevice{a, b}, func() bool { return sameFile(destination, "file", data) })
}

func TestQueuedAcceptanceCannotStartAfterManagerShutdown(t *testing.T) {
	a, b := newDevice(t, "sender"), newDevice(t, "receiver")
	s := createFor(t, a, t.TempDir(), b)
	waitFor(t, "incoming offer", []*testDevice{b}, func() bool { return sessionOf(b.m, s.ID).State == "offered" })
	b.m.mu.Lock()
	r := b.m.jobs[s.ID]
	b.m.mu.Unlock()
	r.command.Lock()
	destination := filepath.Join(t.TempDir(), "not-created-after-shutdown")
	started, done := make(chan struct{}), make(chan error, 1)
	go func() { close(started); _, err := b.m.Accept(context.Background(), s.ID, destination); done <- err }()
	<-started
	// Hold the per-session lifecycle gate while the request resolves its record.
	// Shutdown must win even when an accepted HTTP request is already queued.
	time.Sleep(20 * time.Millisecond)
	if err := b.m.Close(); err != nil {
		t.Fatal(err)
	}
	r.command.Unlock()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "stopping") {
			t.Fatal("queued acceptance survived manager shutdown", err)
		}
	case <-time.After(time.Second):
		t.Fatal("queued acceptance did not return")
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatal("shutdown request created a destination", err)
	}
	b.m.mu.Lock()
	running, folder := r.running, r.saved.Session.Folder
	b.m.mu.Unlock()
	if running || folder != "" {
		t.Fatal("shutdown request changed accepted state", running, folder)
	}
}

// Delay the handler's select until the delegate has returned and its cleanup
// has canceled the stream context. Both cases are now ready, just as when a
// fast delegate finishes before the handler gets scheduled.
type afterDataCleanup struct{ context.Context }

func (c afterDataCleanup) Done() <-chan struct{} {
	done := c.Context.Done()
	<-done
	return done
}

func TestCompletedDataResultSurvivesCleanup(t *testing.T) {
	deadline, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	for _, want := range []error{
		nil,
		status.Error(codes.Aborted, "transfer quantum reached; resume next pass"),
		status.Error(codes.DataLoss, "hash mismatch"),
	} {
		// Exercise both choices of a select with two ready channels.
		for range 32 {
			ctx, cancel := context.WithCancel(deadline)
			got := runData(afterDataCleanup{ctx}, cancel, func() error { return want })
			if got != want {
				t.Errorf("cleanup replaced delegate result %v with %v", want, got)
				break
			}
		}
	}
	if err := deadline.Err(); err != nil {
		t.Fatal("delegate did not release its context", err)
	}
}

func TestTransferQuantumRetriesWithoutFalseAttention(t *testing.T) {
	a, b := newDevice(t, "sender"), newDevice(t, "receiver")
	a.cfg.TransferQuantum = 64 << 10
	a.cfg.UploadLimit = 1 << 20
	a.restart(t)
	source, destination := t.TempDir(), t.TempDir()
	data := make([]byte, 2<<20)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	writeFile(t, source, "large.bin", data)
	s := createFor(t, a, source, b)
	acceptAt(t, b, s.ID, destination)
	deadline := time.Now().Add(20 * time.Second)
	sawPartial := false
	for time.Now().Before(deadline) {
		current := sessionOf(b.m, s.ID)
		if current.State == "attention" {
			t.Fatalf("normal bounded transfer became an error: %s", current.Error)
		}
		if sameFile(destination, "large.bin", data) {
			if !sawPartial || current.Metrics.Failures == 0 {
				t.Fatal("test did not exercise a yielding partial transfer", current.Metrics)
			}
			return
		}
		if current.Metrics.PayloadReceived > 0 {
			sawPartial = true
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("multi-pass transfer did not finish")
}

func TestRetryClassificationPreservesActualFailures(t *testing.T) {
	for _, err := range []error{
		status.Error(codes.Canceled, "context canceled"),
		status.Error(codes.Aborted, "local basis changed during append seeding"),
		status.Error(codes.Aborted, "local basis changed during shifted copy"),
		status.Error(codes.Aborted, "file changed during read: input/output error"),
		status.Error(codes.PermissionDenied, "excluded path"),
		status.Error(codes.Unavailable, "peer disconnected"),
		status.Error(codes.DataLoss, "hash mismatch"),
		errors.New("incomplete or corrupt transfer"),
	} {
		if expectedTransferRetry(err) {
			t.Fatalf("hid genuine failure: %v", err)
		}
	}
	for _, message := range []string{"transfer quantum reached; resume next pass", "revision changed", "source changed during suffix read", "source prefix changed; retry a newer revision"} {
		if !expectedTransferRetry(status.Error(codes.Aborted, message)) {
			t.Fatal("treated expected retry as failure", message)
		}
	}
}
