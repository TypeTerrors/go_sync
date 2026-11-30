package servers

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type appendProbeClient struct {
	pb.FileSyncServiceClient
	appendCalls, rollingCalls, fixedCalls atomic.Int64
}

func (c *appendProbeClient) ReadAppend(ctx context.Context, req *pb.AppendRequest, opts ...grpc.CallOption) (pb.FileSyncService_ReadAppendClient, error) {
	c.appendCalls.Add(1)
	return c.FileSyncServiceClient.ReadAppend(ctx, req, opts...)
}
func (c *appendProbeClient) ReadRollingDelta(ctx context.Context, opts ...grpc.CallOption) (pb.FileSyncService_ReadRollingDeltaClient, error) {
	c.rollingCalls.Add(1)
	return c.FileSyncServiceClient.ReadRollingDelta(ctx, opts...)
}
func (c *appendProbeClient) ReadDelta(ctx context.Context, opts ...grpc.CallOption) (pb.FileSyncService_ReadDeltaClient, error) {
	c.fixedCalls.Add(1)
	return c.FileSyncServiceClient.ReadDelta(ctx, opts...)
}

type appendScriptService struct {
	pb.UnimplementedFileSyncServiceServer
	run func(*pb.AppendRequest, pb.FileSyncService_ReadAppendServer) error
}

func (s *appendScriptService) ReadAppend(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
	return s.run(req, stream)
}

func appendWarmPair(t *testing.T, size, tail int) (*fixture, *fixture, []byte, []byte, *pb.FileEntry, *pb.FileEntry) {
	t.Helper()
	a, b := newFixture(t), newFixture(t)
	serve(t, a)
	base := rollingTestBytes(size, 730)
	write(t, a, "file", base)
	pull(t, b, a)
	expected := copyEntry(b.e.files["file"])
	want := append(append([]byte{}, base...), rollingTestBytes(tail, 731)...)
	write(t, a, "file", want)
	return a, b, base, want, expected, copyEntry(a.e.files["file"])
}

func TestAppendReadsAndTransfersOnlyBoundedSuffix(t *testing.T) {
	for _, size := range []int{1027, 2*1024*1024 + 123} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			const tail = defaultBlockSize + 37
			a, b, _, want, expected, remote := appendWarmPair(t, size, tail)
			client := &appendProbeClient{FileSyncServiceClient: a.client}
			beforeSource, beforeDestination := a.e.Metrics(), b.e.Metrics()
			if err := b.e.pull(context.Background(), client, remote, expected); err != nil {
				t.Fatal(err)
			}
			equalFile(t, b, "file", want)
			if client.appendCalls.Load() != 1 || client.rollingCalls.Load() != 0 || client.fixedCalls.Load() != 0 {
				t.Fatalf("unexpected RPC selection: append=%d rolling=%d fixed=%d", client.appendCalls.Load(), client.rollingCalls.Load(), client.fixedCalls.Load())
			}
			source, destination := a.e.Metrics(), b.e.Metrics()
			if source.SourceRead-beforeSource.SourceRead != tail || source.PayloadSent-beforeSource.PayloadSent != tail || destination.PayloadReceived-beforeDestination.PayloadReceived != tail {
				t.Fatalf("suffix cost: read=%d sent=%d received=%d", source.SourceRead-beforeSource.SourceRead, source.PayloadSent-beforeSource.PayloadSent, destination.PayloadReceived-beforeDestination.PayloadReceived)
			}
			if destination.VerifyRead-beforeDestination.VerifyRead != int64(len(want)) {
				t.Fatal("append skipped the final complete staging-file verification")
			}
			backups, err := filepath.Glob(filepath.Join(b.state, "versions", "*"))
			if err != nil || len(backups) != 0 {
				t.Fatalf("ordinary append retained a full old snapshot: %v (%v)", backups, err)
			}
			assertRollingClean(t, b)
		})
	}
}

func TestAppendOverwriteAndGrowthFallsBackOnce(t *testing.T) {
	a, b, base, want, expected, _ := appendWarmPair(t, 8*defaultBlockSize+31, defaultBlockSize+19)
	want[defaultBlockSize+7] ^= 0xff
	write(t, a, "file", want)
	client := &appendProbeClient{FileSyncServiceClient: a.client}
	before := a.e.Metrics()
	if err := b.e.pull(context.Background(), client, copyEntry(a.e.files["file"]), expected); err != nil {
		t.Fatal(err)
	}
	equalFile(t, b, "file", want)
	if client.appendCalls.Load() != 1 || client.rollingCalls.Load() != 1 || client.fixedCalls.Load() != 0 {
		t.Fatalf("fallback must make one append attempt and one rolling attempt: append=%d rolling=%d fixed=%d", client.appendCalls.Load(), client.rollingCalls.Load(), client.fixedCalls.Load())
	}
	if read := a.e.Metrics().SourceRead - before.SourceRead; read != int64(len(want)-len(base)+len(want)) {
		t.Fatalf("unexpected repeated attempts: source read %d", read)
	}
	backups, err := filepath.Glob(filepath.Join(b.state, "versions", "*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("prefix rewrite must preserve the old version: %v (%v)", backups, err)
	}
	old, err := os.ReadFile(backups[0])
	if err != nil || !bytes.Equal(old, base) {
		t.Fatal("retained version differs from the old live file")
	}
	assertRollingClean(t, b)
}

// Expose all previous transfer protocols, but no ReadAppend. The failed
// negotiation must happen before the receiver seeds its local basis.
type appendLegacyService struct {
	fixedOnlyService
}

func (s *appendLegacyService) ReadRollingDelta(stream pb.FileSyncService_ReadRollingDeltaServer) error {
	return s.service.ReadRollingDelta(stream)
}

func TestAppendOlderPeerFallbackAvoidsDuplicatePreparation(t *testing.T) {
	a, b, _, want, expected, remote := appendWarmPair(t, 3*defaultBlockSize+7, 257)
	legacy := &appendLegacyService{fixedOnlyService: fixedOnlyService{service: &Service{Engine: a.e}}}
	client := &appendProbeClient{FileSyncServiceClient: deltaClient(t, legacy)}
	before := b.e.Metrics()
	if err := b.e.pull(context.Background(), client, remote, expected); err != nil {
		t.Fatal(err)
	}
	equalFile(t, b, "file", want)
	if client.appendCalls.Load() != 1 || client.rollingCalls.Load() != 1 || client.fixedCalls.Load() != 0 {
		t.Fatal("older rolling peer did not receive the normal fallback")
	}
	if read := b.e.Metrics().BasisRead - before.BasisRead; read != expected.FileSize {
		t.Fatalf("unsupported append duplicated basis preparation: %d", read)
	}
	assertRollingClean(t, b)
}

func TestAppendMetadataAdvanceFallsBackToBoundedRolling(t *testing.T) {
	for _, change := range []string{"later append", "rewrite", "shrink"} {
		t.Run(change, func(t *testing.T) {
			a, b, base, advertisedBytes, expected, remote := appendWarmPair(t, 2*defaultBlockSize+17, 8193)
			latest := append(append([]byte{}, advertisedBytes...), rollingTestBytes(2031, 732)...)
			if change == "rewrite" {
				latest = rollingTestBytes(len(advertisedBytes), 733)
			} else if change == "shrink" {
				latest = base[:len(base)/2]
			}
			write(t, a, "file", latest)
			client := &appendProbeClient{FileSyncServiceClient: a.client}
			err := b.e.pull(context.Background(), client, remote, expected)
			if client.appendCalls.Load() != 1 || client.rollingCalls.Load() != 1 {
				t.Fatalf("stale metadata did not choose bounded fallback: append=%d rolling=%d", client.appendCalls.Load(), client.rollingCalls.Load())
			}
			if change == "later append" {
				if err != nil {
					t.Fatal(err)
				}
				equalFile(t, b, "file", advertisedBytes)
			} else {
				if status.Code(err) != codes.Aborted {
					t.Fatalf("changed source did not abort: %v", err)
				}
				equalFile(t, b, "file", base)
			}
			pull(t, b, a)
			equalFile(t, b, "file", latest)
			assertRollingClean(t, b)
		})
	}
}

func TestAppendRejectsMalformedRequests(t *testing.T) {
	a := newFixture(t)
	client := serve(t, a)
	write(t, a, "file", rollingTestBytes(3*defaultBlockSize+17, 734))
	entry := copyEntry(a.e.files["file"])
	cases := map[string]*pb.AppendRequest{
		"missing file":    {},
		"zero offset":     {File: entry, BlockSize: defaultBlockSize},
		"negative offset": {File: entry, Offset: -1, BlockSize: defaultBlockSize},
		"offset at EOF":   {File: entry, Offset: entry.FileSize, BlockSize: defaultBlockSize},
		"offset past EOF": {File: entry, Offset: math.MaxInt64, BlockSize: defaultBlockSize},
		"zero block":      {File: entry, Offset: 1},
		"small block":     {File: entry, Offset: 1, BlockSize: 1023},
		"large block":     {File: entry, Offset: 1, BlockSize: 1<<20 + 1},
	}
	deleted, directory, unsafe := copyEntry(entry), copyEntry(entry), copyEntry(entry)
	deleted.IsDeleted, directory.IsDirectory, unsafe.FileName = true, true, "../outside"
	cases["deleted"] = &pb.AppendRequest{File: deleted, Offset: 1, BlockSize: defaultBlockSize}
	cases["directory"] = &pb.AppendRequest{File: directory, Offset: 1, BlockSize: defaultBlockSize}
	cases["unsafe path"] = &pb.AppendRequest{File: unsafe, Offset: 1, BlockSize: defaultBlockSize}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			stream, err := client.ReadAppend(context.Background(), req)
			if err == nil {
				_, err = stream.Recv()
			}
			if status.Code(err) != codes.InvalidArgument {
				t.Fatalf("malformed request returned %v", err)
			}
		})
	}
	write(t, a, ".gosyncignore", []byte("file\n"))
	stream, err := client.ReadAppend(context.Background(), &pb.AppendRequest{File: entry, Offset: 1, BlockSize: defaultBlockSize})
	if err == nil {
		_, err = stream.Recv()
	}
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("append bypassed exclusions: %v", err)
	}
}

func TestAppendRejectsMalformedAcknowledgementAndChunks(t *testing.T) {
	for name, run := range map[string]func(*pb.AppendRequest, pb.FileSyncService_ReadAppendServer) error{
		"ack offset": func(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
			return stream.Send(&pb.FileChunk{Offset: req.Offset + 1})
		},
		"ack has data": func(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
			return stream.Send(&pb.FileChunk{Offset: req.Offset, ChunkData: []byte("not an acknowledgement")})
		},
		"missing ack": func(_ *pb.AppendRequest, _ pb.FileSyncService_ReadAppendServer) error { return nil },
		"negative offset": func(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
			if err := stream.Send(&pb.FileChunk{Offset: req.Offset}); err != nil {
				return err
			}
			return stream.Send(&pb.FileChunk{Offset: -1, ChunkData: []byte("x")})
		},
		"gap": func(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
			if err := stream.Send(&pb.FileChunk{Offset: req.Offset}); err != nil {
				return err
			}
			return stream.Send(&pb.FileChunk{Offset: req.Offset + 1, ChunkData: []byte("x")})
		},
		"empty data": func(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
			if err := stream.Send(&pb.FileChunk{Offset: req.Offset}); err != nil {
				return err
			}
			return stream.Send(&pb.FileChunk{Offset: req.Offset})
		},
		"oversized block": func(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
			if err := stream.Send(&pb.FileChunk{Offset: req.Offset}); err != nil {
				return err
			}
			return stream.Send(&pb.FileChunk{Offset: req.Offset, ChunkData: make([]byte, defaultBlockSize+1)})
		},
		"beyond EOF": func(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
			if err := stream.Send(&pb.FileChunk{Offset: req.Offset}); err != nil {
				return err
			}
			return stream.Send(&pb.FileChunk{Offset: req.Offset, ChunkData: make([]byte, req.File.FileSize-req.Offset+1)})
		},
		"short coverage": func(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
			if err := stream.Send(&pb.FileChunk{Offset: req.Offset}); err != nil {
				return err
			}
			return stream.Send(&pb.FileChunk{Offset: req.Offset, ChunkData: []byte("x")})
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			base := rollingTestBytes(2*defaultBlockSize, 735)
			write(t, f, "file", base)
			expected := copyEntry(f.e.files["file"])
			tail := 97
			if name == "oversized block" {
				tail = 2*defaultBlockSize + 97 // Isolate the per-chunk bound from EOF.
			}
			remote := rollingSuccessor(expected, append(append([]byte{}, base...), rollingTestBytes(tail, 736)...))
			client := &appendProbeClient{FileSyncServiceClient: deltaClient(t, &appendScriptService{run: func(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
				if err := run(req, stream); err != nil {
					return err
				}
				if name != "short coverage" && name != "missing ack" {
					// If the malformed operation is not validated immediately,
					// this later transport error must not mask the omission.
					return status.Error(codes.Unavailable, "after malformed operation")
				}
				return nil
			}})}
			before := f.e.Metrics()
			if err := f.e.pull(context.Background(), client, remote, expected); err == nil || status.Code(err) == codes.Unavailable {
				t.Fatalf("did not immediately reject malformed append stream: %v", err)
			}
			if client.appendCalls.Load() != 1 || client.rollingCalls.Load() != 0 || client.fixedCalls.Load() != 0 {
				t.Fatal("malformed stream was silently downgraded")
			}
			if name == "ack offset" || name == "ack has data" || name == "missing ack" {
				after := f.e.Metrics()
				if after.BasisRead != before.BasisRead || after.StageWrite != before.StageWrite {
					t.Fatal("prepared basis before a valid acknowledgement")
				}
			}
			equalFile(t, f, "file", base)
			if !sameVersion(expected, f.e.files["file"]) {
				t.Fatal("failed transfer advanced local metadata")
			}
			assertRollingClean(t, f)
		})
	}
}

func TestAppendConcurrentLocalEditSurvives(t *testing.T) {
	for _, mutatePrefix := range []bool{false, true} {
		t.Run(fmt.Sprintf("edit-prefix=%v", mutatePrefix), func(t *testing.T) {
			_, b, base, want, expected, remote := appendWarmPair(t, 3*defaultBlockSize+7, defaultBlockSize+19)
			local := append(append([]byte{}, base...), []byte("local appended data")...)
			if mutatePrefix {
				local = append([]byte{}, base...)
				local[17] ^= 0xff
			}
			before := b.e.Metrics()
			info, err := os.Stat(filepath.Join(b.dir, "file"))
			if err != nil {
				t.Fatal(err)
			}
			client := deltaClient(t, &appendScriptService{run: func(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
				if err := stream.Send(&pb.FileChunk{Offset: req.Offset}); err != nil {
					return err
				}
				// Wait for the old prefix to be seeded before editing the live
				// file. The assembled remote hash will be valid; only the final
				// uncached local-file check can protect this concurrent edit.
				for {
					metrics := b.e.Metrics()
					if metrics.StageWrite-before.StageWrite >= expected.FileSize || metrics.ReflinkBytes > before.ReflinkBytes {
						break
					}
					select {
					case <-stream.Context().Done():
						return stream.Context().Err()
					case <-time.After(time.Millisecond):
					}
				}
				if err := os.WriteFile(filepath.Join(b.dir, "file"), local, 0644); err != nil {
					return err
				}
				// Preserve the timestamp too: attribute/cache trust cannot stand
				// in for the apply-time content check.
				if err := os.Chtimes(filepath.Join(b.dir, "file"), info.ModTime(), info.ModTime()); err != nil {
					return err
				}
				for offset := req.Offset; offset < int64(len(want)); {
					end := min(offset+req.BlockSize, int64(len(want)))
					if err := stream.Send(&pb.FileChunk{Offset: offset, ChunkData: want[offset:end]}); err != nil {
						return err
					}
					offset = end
				}
				return nil
			}})
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := b.e.pull(ctx, client, remote, expected); err == nil || status.Code(err) == codes.DeadlineExceeded {
				t.Fatalf("did not protect concurrent local edit: %v", err)
			}
			equalFile(t, b, "file", local)
		})
	}
}

func TestAppendInterruptedTransferResumesAndRevalidates(t *testing.T) {
	for _, tamper := range []bool{false, true} {
		t.Run(fmt.Sprintf("tamper=%v", tamper), func(t *testing.T) {
			a, b, base, want, expected, remote := appendWarmPair(t, 3*defaultBlockSize+17, 4*defaultBlockSize+29)
			client := deltaClient(t, &appendScriptService{run: func(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
				if err := stream.Send(&pb.FileChunk{Offset: req.Offset}); err != nil {
					return err
				}
				if err := stream.Send(&pb.FileChunk{Offset: req.Offset, ChunkData: want[req.Offset : req.Offset+defaultBlockSize]}); err != nil {
					return err
				}
				return status.Error(codes.Unavailable, "test append interrupted")
			}})
			if err := b.e.pull(context.Background(), client, remote, expected); status.Code(err) != codes.Unavailable {
				t.Fatalf("unexpected interruption: %v", err)
			}
			equalFile(t, b, "file", base)
			stage := filepath.Join(b.dir, resumeName("file"))
			partial, err := os.ReadFile(stage)
			if err != nil || len(partial) < len(base)+defaultBlockSize || !bytes.Equal(partial[:len(base)+defaultBlockSize], want[:len(base)+defaultBlockSize]) {
				t.Fatalf("append partial bytes not retained: %v", err)
			}
			if err := b.e.Close(); err != nil {
				t.Fatal(err)
			}
			if tamper {
				partial[defaultBlockSize+9] ^= 0xff
				if err := os.WriteFile(stage, partial, 0600); err != nil {
					t.Fatal(err)
				}
			}
			// Restart and advance the source again: retained bytes are only
			// a hint for the existing verified delta/resume path.
			want = append(want, rollingTestBytes(113, 737)...)
			write(t, a, "file", want)
			b.e, err = NewEngine(b.dir, b.state, WithTransferLimits(2, 0, 0))
			if err != nil {
				t.Fatal(err)
			}
			probe := &appendProbeClient{FileSyncServiceClient: a.client}
			if err := b.e.Reconcile(context.Background(), probe); err != nil {
				t.Fatal(err)
			}
			equalFile(t, b, "file", want)
			if probe.appendCalls.Load() != 0 || probe.rollingCalls.Load() != 1 {
				t.Fatal("resumed stage bypassed revalidation through the existing delta path")
			}
			assertRollingClean(t, b)
		})
	}
}

func TestAppendQuantumYieldLeavesLivePrefixIntact(t *testing.T) {
	a, b, base, want, expected, remote := appendWarmPair(t, 4*defaultBlockSize+29, 6*defaultBlockSize+17)
	const quantum = 2 * defaultBlockSize
	if err := WithTransferLimits(1, 0, quantum)(a.e); err != nil {
		t.Fatal(err)
	}
	probe := &appendProbeClient{FileSyncServiceClient: a.client}
	before := a.e.Metrics().PayloadSent
	if err := b.e.pull(context.Background(), probe, remote, expected); status.Code(err) != codes.Aborted {
		t.Fatalf("append did not yield: %v", err)
	}
	if sent := a.e.Metrics().PayloadSent - before; sent > quantum+defaultBlockSize || sent < quantum {
		t.Fatalf("append quantum ignored: %d", sent)
	}
	equalFile(t, b, "file", base)
	for attempt := 0; attempt < 10; attempt++ {
		err := b.e.pull(context.Background(), probe, remote, expected)
		if err == nil {
			equalFile(t, b, "file", want)
			if probe.appendCalls.Load() != 1 || probe.rollingCalls.Load() == 0 {
				t.Fatal("quantum resume did not use the verified existing delta path")
			}
			assertRollingClean(t, b)
			return
		}
		if status.Code(err) != codes.Aborted {
			t.Fatal(err)
		}
		equalFile(t, b, "file", base)
	}
	t.Fatal("append quantum retries failed to converge")
}

func TestAppendServerHonorsRequestedChunkSizeAndCancellation(t *testing.T) {
	a := newFixture(t)
	client := serve(t, a)
	data := rollingTestBytes(3*defaultBlockSize+17, 738)
	write(t, a, "file", data)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	const offset, block = 113, 1024
	stream, err := client.ReadAppend(ctx, &pb.AppendRequest{File: copyEntry(a.e.files["file"]), Offset: offset, BlockSize: block})
	if err != nil {
		t.Fatal(err)
	}
	ack, err := stream.Recv()
	if err != nil || ack.Offset != offset || len(ack.ChunkData) != 0 {
		t.Fatalf("invalid ack: %v %v", ack, err)
	}
	var got []byte
	next := int64(offset)
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if chunk.Offset != next || len(chunk.ChunkData) == 0 || len(chunk.ChunkData) > block {
			t.Fatal("invalid requested chunk size/offset")
		}
		got = append(got, chunk.ChunkData...)
		next += int64(len(chunk.ChunkData))
	}
	if !bytes.Equal(got, data[offset:]) {
		t.Fatal("suffix content differs")
	}
	canceled, stop := context.WithCancel(context.Background())
	stop()
	stream, err = client.ReadAppend(canceled, &pb.AppendRequest{File: copyEntry(a.e.files["file"]), Offset: offset, BlockSize: block})
	if err == nil {
		_, err = stream.Recv()
	}
	if status.Code(err) != codes.Canceled {
		t.Fatalf("ignored cancellation: %v", err)
	}
}

func TestAppendUnscannedSourceChangesNeverPublishWrongSnapshot(t *testing.T) {
	for _, change := range []string{"later append", "prefix rewrite", "suffix rewrite", "shrink"} {
		t.Run(change, func(t *testing.T) {
			a, b, base, advertised, expected, remote := appendWarmPair(t, 2*defaultBlockSize+13, defaultBlockSize+7)
			latest := append([]byte{}, advertised...)
			switch change {
			case "later append":
				latest = append(latest, rollingTestBytes(97, 739)...)
			case "prefix rewrite":
				latest[17] ^= 0xff
			case "suffix rewrite":
				latest[len(base)+19] ^= 0xff
			case "shrink":
				latest = latest[:len(base)-1]
			}
			// Simulate a writer racing after advertisement but before another
			// scan. Do not advance the source's metadata yet.
			if err := os.WriteFile(filepath.Join(a.dir, "file"), latest, 0644); err != nil {
				t.Fatal(err)
			}
			client := &appendProbeClient{FileSyncServiceClient: a.client}
			before := a.e.Metrics()
			err := b.e.pull(context.Background(), client, remote, expected)
			if client.appendCalls.Load() != 1 {
				t.Fatal("did not attempt append")
			}
			if change == "later append" || change == "prefix rewrite" {
				// A prefix-only rewrite does not make the requested older
				// snapshot unrepresentable: its old prefix is already local.
				// Only that exact advertised hash may be published.
				if err != nil {
					t.Fatal(err)
				}
				equalFile(t, b, "file", advertised)
				if client.rollingCalls.Load() != 0 || a.e.Metrics().SourceRead-before.SourceRead != int64(len(advertised)-len(base)) {
					t.Fatal("append read beyond the requested suffix")
				}
			} else {
				if err == nil {
					t.Fatal("published a changed/shrunk source snapshot")
				}
				equalFile(t, b, "file", base)
			}
			if err := a.e.Scan(); err != nil {
				t.Fatal(err)
			}
			pull(t, b, a)
			equalFile(t, b, "file", latest)
			assertRollingClean(t, b)
		})
	}
}

type appendDecliningService struct {
	appendLegacyService
	code codes.Code
	ack  bool
}

func (s *appendDecliningService) ReadAppend(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
	if s.ack {
		if err := stream.Send(&pb.FileChunk{Offset: req.Offset}); err != nil {
			return err
		}
	}
	return status.Error(s.code, "test append refusal")
}

func TestAppendFallbackIsLimitedToNegotiation(t *testing.T) {
	for _, tc := range []struct {
		name          string
		code          codes.Code
		ack, fallback bool
	}{
		{"snapshot declined before ack", codes.FailedPrecondition, false, true},
		{"unimplemented before ack", codes.Unimplemented, false, true},
		{"permission failure", codes.PermissionDenied, false, false},
		{"transport failure", codes.Unavailable, false, false},
		{"snapshot failure after ack", codes.FailedPrecondition, true, false},
		{"unimplemented after ack", codes.Unimplemented, true, false},
		{"transport failure after ack", codes.Unavailable, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b, base, want, expected, remote := appendWarmPair(t, 2*defaultBlockSize+17, 97)
			server := &appendDecliningService{appendLegacyService: appendLegacyService{fixedOnlyService: fixedOnlyService{service: &Service{Engine: a.e}}}, code: tc.code, ack: tc.ack}
			client := &appendProbeClient{FileSyncServiceClient: deltaClient(t, server)}
			before := b.e.Metrics()
			err := b.e.pull(context.Background(), client, remote, expected)
			if client.appendCalls.Load() != 1 {
				t.Fatal("did not negotiate append")
			}
			if tc.fallback {
				if err != nil {
					t.Fatal(err)
				}
				if client.rollingCalls.Load() != 1 || client.fixedCalls.Load() != 0 {
					t.Fatal("did not fall back once to rolling")
				}
				equalFile(t, b, "file", want)
				if b.e.Metrics().BasisRead-before.BasisRead != expected.FileSize {
					t.Fatal("declined append duplicated preparation")
				}
				assertRollingClean(t, b)
			} else {
				wantCode := tc.code
				if tc.ack && tc.code == codes.Unimplemented {
					wantCode = codes.Unknown // an accepted stream cannot decline capability
				}
				if status.Code(err) != wantCode {
					t.Fatalf("unexpected failure: %v", err)
				}
				if client.rollingCalls.Load() != 0 || client.fixedCalls.Load() != 0 {
					t.Fatal("non-negotiation failure was downgraded")
				}
				equalFile(t, b, "file", base)
				if !tc.ack && b.e.Metrics().BasisRead != before.BasisRead {
					t.Fatal("failed handshake read the basis")
				}
			}
		})
	}
}

func TestAppendSkipsUnrelatedOrNongrowingChanges(t *testing.T) {
	for _, change := range []string{"overwrite", "shrink", "different origin"} {
		t.Run(change, func(t *testing.T) {
			a, b, base, _, expected, _ := appendWarmPair(t, 3*defaultBlockSize+13, 113)
			want := append([]byte{}, base...)
			source := a
			if change == "overwrite" {
				want[9] ^= 0xff
			}
			if change == "shrink" {
				want = want[:defaultBlockSize+7]
			}
			if change == "different origin" {
				source = newFixture(t)
				serve(t, source)
				// First copy the same base version, then originate an append
				// from this third peer so its causal history includes the base.
				serve(t, b)
				pull(t, source, b)
				want = append(want, rollingTestBytes(113, 740)...)
			}
			write(t, source, "file", want)
			probe := &appendProbeClient{FileSyncServiceClient: source.client}
			if err := b.e.pull(context.Background(), probe, copyEntry(source.e.files["file"]), expected); err != nil {
				t.Fatal(err)
			}
			equalFile(t, b, "file", want)
			if probe.appendCalls.Load() != 0 {
				t.Fatal("used append optimization for an ineligible change")
			}
			assertRollingClean(t, b)
		})
	}
}

func TestAppendChangedLocalBasisSizeDeclinesBeforeNetwork(t *testing.T) {
	for _, change := range []string{"local append", "local shrink"} {
		t.Run(change, func(t *testing.T) {
			a, b, base, _, expected, remote := appendWarmPair(t, 2*defaultBlockSize+17, 97)
			local := append(append([]byte{}, base...), 1)
			if change == "local shrink" {
				local = local[:len(base)-1]
			}
			// The filesystem can change before the watcher publishes new
			// metadata. A recorded length alone cannot authorize append reuse.
			if err := os.WriteFile(filepath.Join(b.dir, "file"), local, 0644); err != nil {
				t.Fatal(err)
			}
			client := &appendProbeClient{FileSyncServiceClient: a.client}
			err := b.e.pull(context.Background(), client, remote, expected)
			if err == nil {
				t.Fatal("replaced an unscanned local edit")
			}
			if client.appendCalls.Load() != 0 || client.rollingCalls.Load() != 1 {
				t.Fatal("changed live basis was used for an append request")
			}
			equalFile(t, b, "file", local)
		})
	}
}
