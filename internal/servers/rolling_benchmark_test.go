package servers

import (
	"context"
	"math/rand"
	"net"
	"testing"
	"time"

	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

// Expose the pre-rolling protocol, including identical manifest handling. The
// production receiver must fall back to ReadDelta when the newer RPC is absent.
type fixedOnlyBenchmarkService struct {
	pb.UnimplementedFileSyncServiceServer
	service *Service
}

func (s *fixedOnlyBenchmarkService) ListFiles(ctx context.Context, req *pb.Empty) (*pb.FileList, error) {
	return s.service.ListFiles(ctx, req)
}

func (s *fixedOnlyBenchmarkService) ExchangeManifest(stream pb.FileSyncService_ExchangeManifestServer) error {
	return s.service.ExchangeManifest(stream)
}

func (s *fixedOnlyBenchmarkService) ReadDelta(stream pb.FileSyncService_ReadDeltaServer) error {
	return s.service.ReadDelta(stream)
}

func (s *fixedOnlyBenchmarkService) ReadFile(req *pb.FileEntry, stream pb.FileSyncService_ReadFileServer) error {
	return s.service.ReadFile(req, stream)
}

func serveFixedBenchmark(b *testing.B, f *fixture) {
	b.Helper()
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	pb.RegisterFileSyncServiceServer(server, &fixedOnlyBenchmarkService{service: &Service{Engine: f.e, ChunkSize: defaultBlockSize}})
	go server.Serve(listener)
	b.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///fixed-benchmark", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
		return listener.Dial()
	}))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { conn.Close() })
	f.client = pb.NewFileSyncServiceClient(conn)
}

// BenchmarkShiftedTransferWorkloads compares production negotiation with a
// fixed-offset-only peer over local gRPC. It is not a LAN throughput benchmark.
// Preparing and synchronizing the 2 MiB basis and checking final bytes are
// excluded. Timed work covers local edit detection, transfer, final integrity
// verification, and publication. Payload excludes protocol/TLS overhead;
// read/write counters measure logical application I/O, not physical disk traffic.
// The fixed-fallback timing includes unsupported-RPC negotiation; it measures
// compatibility behavior, not the old matching algorithm in isolation.
func BenchmarkShiftedTransferWorkloads(b *testing.B) {
	for _, mode := range []string{"rolling", "fixed-fallback"} {
		b.Run(mode, func(b *testing.B) {
			for _, workload := range []string{"prefix-insert", "middle-insert", "overwrite", "append", "rewrite"} {
				b.Run(workload, func(b *testing.B) {
					b.StopTimer()
					b.ReportAllocs()
					source, destination := newFixture(b), newFixture(b)
					if mode == "rolling" {
						serve(b, source)
					} else {
						serveFixedBenchmark(b, source)
					}
					base := make([]byte, 2*1024*1024)
					if _, err := rand.New(rand.NewSource(472019)).Read(base); err != nil {
						b.Fatal(err)
					}
					changed := append([]byte(nil), base...)
					insertion := []byte("a small insertion shifts the remaining original bytes\n")
					switch workload {
					case "prefix-insert":
						changed = append(append([]byte(nil), insertion...), base...)
					case "middle-insert":
						offset := len(base)/2 + 17
						changed = append(append(append([]byte(nil), base[:offset]...), insertion...), base[offset:]...)
					case "overwrite":
						changed[70000] ^= 0xff
					case "append":
						changed = append(changed, insertion...)
					case "rewrite":
						rand.New(rand.NewSource(472020)).Read(changed)
					}
					var payload, received, reused, reads, writes, nanos int64
					for i := 0; i < b.N; i++ {
						write(b, source, "file", base)
						pull(b, destination, source)
						beforeSource, beforeDestination := source.e.Metrics(), destination.e.Metrics()
						b.StartTimer()
						started := time.Now()
						write(b, source, "file", changed)
						pull(b, destination, source)
						nanos += time.Since(started).Nanoseconds()
						b.StopTimer()
						equalFile(b, destination, "file", changed)
						afterSource, afterDestination := source.e.Metrics(), destination.e.Metrics()
						payload += afterSource.PayloadSent - beforeSource.PayloadSent
						received += afterDestination.PayloadReceived - beforeDestination.PayloadReceived
						reused += afterSource.Reused - beforeSource.Reused
						reads += afterSource.ReadBytes() + afterDestination.ReadBytes() - beforeSource.ReadBytes() - beforeDestination.ReadBytes()
						writes += afterSource.WriteBytes() + afterDestination.WriteBytes() - beforeSource.WriteBytes() - beforeDestination.WriteBytes()
					}
					n := float64(b.N)
					b.ReportMetric(float64(payload)/n, "payload-B/op")
					b.ReportMetric(float64(received)/n, "received-B/op")
					b.ReportMetric(float64(reused)/n, "reused-B/op")
					b.ReportMetric(float64(reads)/n, "read-B/op")
					b.ReportMetric(float64(writes)/n, "write-B/op")
					b.ReportMetric(float64(nanos)/n/1e6, "converge-ms/op")
				})
			}
		})
	}
}
