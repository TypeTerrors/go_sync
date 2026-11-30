//go:build linux || darwin

package servers

import (
	"context"
	"io"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

// Keep the preceding release's rolling/fixed/full capabilities. Any later
// append-specific RPC is intentionally inherited as Unimplemented.
type appendBaselineService struct {
	pb.UnimplementedFileSyncServiceServer
	service *Service
}

func (s *appendBaselineService) ListFiles(ctx context.Context, req *pb.Empty) (*pb.FileList, error) {
	return s.service.ListFiles(ctx, req)
}
func (s *appendBaselineService) ExchangeManifest(stream pb.FileSyncService_ExchangeManifestServer) error {
	return s.service.ExchangeManifest(stream)
}
func (s *appendBaselineService) ReadRollingDelta(stream pb.FileSyncService_ReadRollingDeltaServer) error {
	return s.service.ReadRollingDelta(stream)
}
func (s *appendBaselineService) ReadDelta(stream pb.FileSyncService_ReadDeltaServer) error {
	return s.service.ReadDelta(stream)
}
func (s *appendBaselineService) ReadFile(req *pb.FileEntry, stream pb.FileSyncService_ReadFileServer) error {
	return s.service.ReadFile(req, stream)
}

func serveAppendBaseline(b *testing.B, f *fixture) {
	b.Helper()
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	pb.RegisterFileSyncServiceServer(server, &appendBaselineService{service: &Service{Engine: f.e, ChunkSize: defaultBlockSize}})
	go server.Serve(listener)
	b.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///append-baseline", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
		return listener.Dial()
	}))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { conn.Close() })
	f.client = pb.NewFileSyncServiceClient(conn)
}

func appendBenchmarkCPU(b *testing.B) time.Duration {
	b.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		b.Fatal(err)
	}
	return time.Duration(usage.Utime.Sec+usage.Stime.Sec)*time.Second + time.Duration(usage.Utime.Usec+usage.Stime.Usec)*time.Microsecond
}

func appendBenchmarkWrite(b *testing.B, name string, tail []byte, patchOffset int64, patch byte) {
	b.Helper()
	file, err := os.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		b.Fatal(err)
	}
	if patchOffset >= 0 {
		_, err = file.WriteAt([]byte{patch}, patchOffset)
	}
	if err == nil {
		_, err = file.Seek(0, io.SeekEnd)
	}
	if err == nil {
		_, err = file.Write(tail)
	}
	closeErr := file.Close()
	if err != nil {
		b.Fatal(err)
	}
	if closeErr != nil {
		b.Fatal(closeErr)
	}
}

// BenchmarkGrowingSnapshots measures eight serialized append snapshots, not a
// rate-limited or Internet download. The initial 2 MiB+123-byte basis is synced
// before timing; each timed step writes an unbuffered 256 KiB tail, closes the
// writer, scans, reconciles, verifies, and publishes. The control also overwrites
// one earlier byte per step. Both source and final replica are checked afterward.
//
// Run with -benchtime=1x -count=3 for independently initialized repetitions.
// Production runs before rolling-fallback, so cache/order bias can affect timing.
// The baseline includes failed append-capability negotiation after that RPC is
// implemented; it is not an isolated timing of an old binary. Local bufconn has
// no LAN/TLS cost. Payload omits metadata/framing. Engine logical I/O counters
// omit producer writes and are not physical storage traffic. CPU is process-wide
// user+system time, including both engines and their background goroutines; it
// excludes fixture setup, final comparisons, and other host processes. No
// producer fsync is requested; the engines' own staging/publication work remains
// included. Go B/op reports allocated heap, not peak RSS or total system memory.
func BenchmarkGrowingSnapshots(b *testing.B) {
	const initial = 2*1024*1024 + 123
	const increment = 256 * 1024
	const steps = 8
	for _, mode := range []string{"production", "rolling-fallback"} {
		b.Run(mode, func(b *testing.B) {
			for _, workload := range []string{"append", "overwrite-and-grow"} {
				b.Run(workload, func(b *testing.B) {
					b.StopTimer()
					b.ReportAllocs()
					source, destination := newFixture(b), newFixture(b)
					if mode == "production" {
						serve(b, source)
					} else {
						serveAppendBaseline(b, source)
					}
					data := make([]byte, initial+steps*increment)
					rand.New(rand.NewSource(508217)).Read(data)
					want := append([]byte(nil), data...)
					if workload == "overwrite-and-grow" {
						for step := 0; step < steps; step++ {
							want[17+step*133] ^= 0x80
						}
					}
					var payload, received, reused, reads, writes, scanRead, sourceRead, basisRead, verifyRead, stageWrite, reflink, nanos, cpuNanos int64
					for iteration := 0; iteration < b.N; iteration++ {
						write(b, source, "download", data[:initial])
						pull(b, destination, source)
						beforeSource, beforeDestination := source.e.Metrics(), destination.e.Metrics()
						beforeCPU := appendBenchmarkCPU(b)
						b.StartTimer()
						started := time.Now()
						for step := 0; step < steps; step++ {
							patchOffset := int64(-1)
							var patch byte
							if workload == "overwrite-and-grow" {
								patchOffset = int64(17 + step*133)
								patch = want[patchOffset]
							}
							start := initial + step*increment
							appendBenchmarkWrite(b, filepath.Join(source.dir, "download"), data[start:start+increment], patchOffset, patch)
							if err := source.e.Scan(); err != nil {
								b.Fatal(err)
							}
							pull(b, destination, source)
						}
						nanos += time.Since(started).Nanoseconds()
						b.StopTimer()
						cpuNanos += int64(appendBenchmarkCPU(b) - beforeCPU)
						equalFile(b, source, "download", want)
						equalFile(b, destination, "download", want)
						a, z := source.e.Metrics(), destination.e.Metrics()
						payload += a.PayloadSent - beforeSource.PayloadSent
						received += z.PayloadReceived - beforeDestination.PayloadReceived
						reused += a.Reused - beforeSource.Reused
						reads += a.ReadBytes() + z.ReadBytes() - beforeSource.ReadBytes() - beforeDestination.ReadBytes()
						writes += a.WriteBytes() + z.WriteBytes() - beforeSource.WriteBytes() - beforeDestination.WriteBytes()
						scanRead += a.ScanRead + z.ScanRead - beforeSource.ScanRead - beforeDestination.ScanRead
						sourceRead += a.SourceRead - beforeSource.SourceRead
						basisRead += z.BasisRead - beforeDestination.BasisRead
						verifyRead += z.VerifyRead - beforeDestination.VerifyRead
						stageWrite += z.StageWrite - beforeDestination.StageWrite
						reflink += z.ReflinkBytes - beforeDestination.ReflinkBytes
					}
					n := float64(b.N)
					b.ReportMetric(float64(payload)/n, "payload-B/op")
					b.ReportMetric(float64(received)/n, "received-B/op")
					b.ReportMetric(float64(reused)/n, "reused-B/op")
					b.ReportMetric(float64(reads)/n, "read-B/op")
					b.ReportMetric(float64(writes)/n, "write-B/op")
					b.ReportMetric(float64(scanRead)/n, "scan-read-B/op")
					b.ReportMetric(float64(sourceRead)/n, "source-read-B/op")
					b.ReportMetric(float64(basisRead)/n, "basis-read-B/op")
					b.ReportMetric(float64(verifyRead)/n, "verify-read-B/op")
					b.ReportMetric(float64(stageWrite)/n, "stage-write-B/op")
					b.ReportMetric(float64(reflink)/n, "reflink-B/op")
					b.ReportMetric(float64(nanos)/n/1e6, "converge-ms/op")
					b.ReportMetric(float64(cpuNanos)/n/1e6, "cpu-ms/op")
					b.ReportMetric(steps, "snapshots/op")
					b.ReportMetric(initial+steps*increment, "final-B/op")
				})
			}
		})
	}
}
