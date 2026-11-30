package servers

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type lifecycleProbe struct {
	pb.UnimplementedFileSyncServiceServer
	entered chan struct{}
}

func (s *lifecycleProbe) Announce(ctx context.Context, _ *pb.Empty) (*pb.Announcement, error) {
	select {
	case s.entered <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return nil, status.FromContextError(ctx.Err()).Err()
}

type independentProbe struct {
	pb.UnimplementedTransferSessionServiceServer
}

func (*independentProbe) Device(context.Context, *pb.Empty) (*pb.SessionDevice, error) {
	return &pb.SessionDevice{Protocol: 1}, nil
}

func TestStoppingPermanentJobCancelsItsRPCsButKeepsSessionNamespace(t *testing.T) {
	var mu sync.Mutex
	job, stop := context.WithCancel(context.Background())
	defer stop()
	var active context.Context = job
	server := grpc.NewServer(FolderServerOptions("permanent", func() context.Context { mu.Lock(); defer mu.Unlock(); return active })...)
	probe := &lifecycleProbe{entered: make(chan struct{}, 1)}
	pb.RegisterFileSyncServiceServer(server, probe)
	pb.RegisterTransferSessionServiceServer(server, &independentProbe{})
	listener := bufconn.Listen(1 << 20)
	go server.Serve(listener)
	defer server.Stop()
	conn, err := grpc.NewClient("passthrough:///local", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	legacy := pb.NewFileSyncServiceClient(conn)
	if _, err = legacy.Announce(folderContext(ctx, "wrong"), &pb.Empty{}); status.Code(err) != codes.PermissionDenied {
		t.Fatal("legacy auth changed", err)
	}
	done := make(chan error, 1)
	go func() { _, err := legacy.Announce(folderContext(ctx, "permanent"), &pb.Empty{}); done <- err }()
	select {
	case <-probe.entered:
	case <-ctx.Done():
		t.Fatal("RPC did not start")
	}
	mu.Lock()
	active = nil
	mu.Unlock()
	stop()
	select {
	case err := <-done:
		if status.Code(err) != codes.Canceled {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("stopping job failed to cancel its RPC")
	}
	if _, err = legacy.Announce(folderContext(ctx, "permanent"), &pb.Empty{}); status.Code(err) != codes.Unavailable {
		t.Fatal("stopped job remains accessible", err)
	}
	stream, err := legacy.ExchangeManifest(folderContext(ctx, "permanent"))
	if err != nil {
		t.Fatal(err)
	}
	stream.CloseSend()
	if _, err = stream.Recv(); status.Code(err) != codes.Unavailable {
		t.Fatal("stopped job stream remains accessible", err)
	}
	// Session handlers have their own authorization and lifetime; the permanent
	// folder ID and worker state must not prevent capability negotiation.
	if _, err = pb.NewTransferSessionServiceClient(conn).Device(ctx, &pb.Empty{}); err != nil {
		t.Fatal("permanent stop disabled session service", err)
	}
}
