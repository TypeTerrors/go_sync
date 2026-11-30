package servers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"math/rand"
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

func rollingTestBytes(size int, seed int64) []byte {
	data := make([]byte, size)
	rand.New(rand.NewSource(seed)).Read(data)
	return data
}

func TestRollingWireReusesShiftedContent(t *testing.T) {
	// Non-repeating input is essential: a repeated byte pattern can conceal a
	// positional-only implementation by matching a different unchanged block.
	for _, tc := range []struct {
		name       string
		size       int
		edit       func([]byte) []byte
		maxPayload int64
	}{
		{"prefix insertion across signature batches", (hashBatchSize+3)*defaultBlockSize + 123, func(b []byte) []byte {
			return append([]byte("a new heading\n"), b...)
		}, 2 * defaultBlockSize},
		{"middle insertion", 32*defaultBlockSize + 123, func(b []byte) []byte {
			at := 7*defaultBlockSize + 37
			out := append([]byte{}, b[:at]...)
			out = append(out, rollingTestBytes(8193, 2)...)
			return append(out, b[at:]...)
		}, 3 * defaultBlockSize},
		{"prefix deletion", 32*defaultBlockSize + 123, func(b []byte) []byte { return b[7919:] }, 2 * defaultBlockSize},
		{"middle deletion", 32*defaultBlockSize + 123, func(b []byte) []byte {
			at := 9*defaultBlockSize + 113
			return append(append([]byte{}, b[:at]...), b[at+2137:]...)
		}, 3 * defaultBlockSize},
		{"last block moved first", 24 * defaultBlockSize, func(b []byte) []byte {
			at := len(b) - defaultBlockSize
			return append(append([]byte{}, b[at:]...), b[:at]...)
		}, 0},
		{"first block moved last", 24 * defaultBlockSize, func(b []byte) []byte {
			return append(append([]byte{}, b[defaultBlockSize:]...), b[:defaultBlockSize]...)
		}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := newFixture(t), newFixture(t)
			serve(t, a)
			base := rollingTestBytes(tc.size, 1)
			write(t, a, "file", base)
			pull(t, b, a)
			want := tc.edit(base)
			write(t, a, "file", want)
			sent, received := a.e.Metrics().PayloadSent, b.e.Metrics().PayloadReceived
			pull(t, b, a)
			equalFile(t, b, "file", want)
			sent = a.e.Metrics().PayloadSent - sent
			received = b.e.Metrics().PayloadReceived - received
			if sent != received || sent > tc.maxPayload || sent >= int64(len(want))/8 {
				t.Fatalf("literal payload sent=%d received=%d, maximum=%d for %d-byte result", sent, received, tc.maxPayload, len(want))
			}
			t.Logf("%d result bytes, %d literal bytes", len(want), sent)
			assertRollingClean(t, b)
		})
	}
}

// A service compiled before rolling support still exposes the original delta
// RPC. New receivers must negotiate down without needing a full-file transfer.
type fixedOnlyService struct {
	pb.UnimplementedFileSyncServiceServer
	service *Service
	calls   atomic.Int64
}

func (s *fixedOnlyService) ListFiles(ctx context.Context, req *pb.Empty) (*pb.FileList, error) {
	return s.service.ListFiles(ctx, req)
}
func (s *fixedOnlyService) ReadDelta(stream pb.FileSyncService_ReadDeltaServer) error {
	s.calls.Add(1)
	return s.service.ReadDelta(stream)
}
func (s *fixedOnlyService) ReadFile(req *pb.FileEntry, stream pb.FileSyncService_ReadFileServer) error {
	return s.service.ReadFile(req, stream)
}

func TestRollingFallsBackToFixedDelta(t *testing.T) {
	a, b := newFixture(t), newFixture(t)
	legacy := &fixedOnlyService{service: &Service{Engine: a.e}}
	a.client = deltaClient(t, legacy)
	base := rollingTestBytes(12*defaultBlockSize, 3)
	write(t, a, "file", base)
	pull(t, b, a)
	want := append([]byte("inserted"), base...)
	write(t, a, "file", want)
	before := a.e.Metrics().PayloadSent
	pull(t, b, a)
	equalFile(t, b, "file", want)
	if legacy.calls.Load() != 2 || a.e.Metrics().PayloadSent-before != int64(len(want)) {
		t.Fatalf("fixed fallback calls=%d payload=%d", legacy.calls.Load(), a.e.Metrics().PayloadSent-before)
	}
	assertRollingClean(t, b)
}

func TestRollingServerPreservesOldDeltaProtocol(t *testing.T) {
	a := newFixture(t)
	client := serve(t, a)
	base := rollingTestBytes(3*defaultBlockSize+17, 4)
	want := append([]byte{}, base...)
	want[defaultBlockSize+37] ^= 0xff
	write(t, a, "file", want)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stream, err := client.ReadDelta(ctx)
	if err != nil {
		t.Fatal(err)
	}
	request := &pb.DeltaRequest{File: copyEntry(a.e.files["file"]), BlockSize: defaultBlockSize}
	for offset := 0; offset < len(base); offset += defaultBlockSize {
		sum := sha256.Sum256(base[offset:min(offset+defaultBlockSize, len(base))])
		request.Basis = append(request.Basis, &pb.ChunkHash{Offset: int64(offset), Hash: sum[:]})
	}
	if err := stream.Send(request); err != nil {
		t.Fatal(err)
	}
	if err := stream.CloseSend(); err != nil {
		t.Fatal(err)
	}
	got := append([]byte{}, base...)
	var payload int
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if chunk.Offset < 0 || chunk.Offset+int64(len(chunk.ChunkData)) > int64(len(got)) {
			t.Fatal("invalid old-protocol range")
		}
		copy(got[chunk.Offset:], chunk.ChunkData)
		payload += len(chunk.ChunkData)
	}
	if !bytes.Equal(got, want) || payload != defaultBlockSize {
		t.Fatalf("legacy receiver result equal=%v payload=%d", bytes.Equal(got, want), payload)
	}
}

type rollingScriptService struct {
	pb.UnimplementedFileSyncServiceServer
	run func(pb.FileSyncService_ReadRollingDeltaServer, *pb.RollingDeltaRequest, []*pb.RollingBlock) error
}

func (s *rollingScriptService) ReadRollingDelta(stream pb.FileSyncService_ReadRollingDeltaServer) error {
	header, err := stream.Recv()
	if err != nil {
		return err
	}
	if header.File == nil || header.BlockSize != defaultBlockSize || len(header.Basis) != 0 {
		return fmt.Errorf("unexpected rolling header")
	}
	if err := stream.Send(&pb.RollingDeltaChunk{Ready: true}); err != nil {
		return err
	}
	var blocks []*pb.RollingBlock
	for {
		req, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if req.File != nil || req.BlockSize != 0 || req.BasisSize != 0 || len(req.Basis) > hashBatchSize {
			return fmt.Errorf("invalid signature batch")
		}
		blocks = append(blocks, req.Basis...)
	}
	return s.run(stream, header, blocks)
}

func rollingSuccessor(base *pb.FileEntry, data []byte) *pb.FileEntry {
	entry := copyEntry(base)
	entry.Revision++
	entry.FileSize = int64(len(data))
	sum := sha256.Sum256(data)
	entry.Hash = hex.EncodeToString(sum[:])
	return entry
}

func assertRollingClean(t *testing.T, f *fixture) {
	t.Helper()
	staged, err := filepath.Glob(filepath.Join(f.dir, stagePrefix+"*"))
	if err != nil || len(staged) != 0 {
		t.Fatalf("staging/basis files remain: %v (%v)", staged, err)
	}
	journals, err := filepath.Glob(filepath.Join(f.state, "transfers", "*.json"))
	if err != nil || len(journals) != 0 {
		t.Fatalf("transfer journals remain: %v (%v)", journals, err)
	}
}

func TestRollingRejectsMalformedOutput(t *testing.T) {
	for name, alter := range map[string]func(*pb.RollingDeltaChunk){
		"negative output":        func(c *pb.RollingDeltaChunk) { c.Offset = -1 },
		"output gap":             func(c *pb.RollingDeltaChunk) { c.Offset = 1 },
		"negative basis":         func(c *pb.RollingDeltaChunk) { c.BasisOffset = -defaultBlockSize },
		"unaligned basis":        func(c *pb.RollingDeltaChunk) { c.BasisOffset = 1 },
		"basis outside file":     func(c *pb.RollingDeltaChunk) { c.BasisOffset = 3 * defaultBlockSize },
		"overflow basis range":   func(c *pb.RollingDeltaChunk) { c.BasisOffset = math.MaxInt64 - (defaultBlockSize - 1) },
		"wrong copy hash":        func(c *pb.RollingDeltaChunk) { c.Hash = make([]byte, sha256.Size) },
		"short copy hash":        func(c *pb.RollingDeltaChunk) { c.Hash = []byte("bad") },
		"unadvertised length":    func(c *pb.RollingDeltaChunk) { c.Length-- },
		"mixed literal and copy": func(c *pb.RollingDeltaChunk) { c.Literal = []byte("mixed") },
		"unexpected ready":       func(c *pb.RollingDeltaChunk) { c.Ready = true },
		"empty operation":        func(c *pb.RollingDeltaChunk) { *c = pb.RollingDeltaChunk{} },
		"oversize literal":       func(c *pb.RollingDeltaChunk) { *c = pb.RollingDeltaChunk{Literal: make([]byte, defaultBlockSize+1)} },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			base := rollingTestBytes(3*defaultBlockSize, 5)
			write(t, f, "file", base)
			expected := copyEntry(f.e.files["file"])
			remote := rollingSuccessor(expected, rollingTestBytes(len(base), 6))
			client := deltaClient(t, &rollingScriptService{run: func(stream pb.FileSyncService_ReadRollingDeltaServer, _ *pb.RollingDeltaRequest, blocks []*pb.RollingBlock) error {
				if len(blocks) == 0 {
					return fmt.Errorf("no signatures supplied")
				}
				block := blocks[0]
				chunk := &pb.RollingDeltaChunk{BasisOffset: block.Offset, Length: block.Length, Hash: block.Hash}
				alter(chunk)
				if err := stream.Send(chunk); err != nil {
					return err
				}
				// Invalid operations must be rejected immediately, not retained
				// as reusable partial content until eventual whole-file hashing.
				return status.Error(codes.Unavailable, "test disconnect after invalid operation")
			}})
			if err := f.e.pull(context.Background(), client, remote, expected); err == nil || status.Code(err) == codes.Unavailable {
				t.Fatalf("did not reject malformed rolling operation immediately: %v", err)
			}
			equalFile(t, f, "file", base)
			assertRollingClean(t, f)
		})
	}
}

func TestRollingDetectsLocalEditAfterSignatures(t *testing.T) {
	for _, copyBasis := range []bool{false, true} {
		t.Run(fmt.Sprintf("copy=%v", copyBasis), func(t *testing.T) {
			f := newFixture(t)
			base := rollingTestBytes(3*defaultBlockSize, 7)
			write(t, f, "file", base)
			expected := copyEntry(f.e.files["file"])
			want := append(append([]byte{}, base[defaultBlockSize:]...), base[:defaultBlockSize]...)
			remote := rollingSuccessor(expected, want)
			local := rollingTestBytes(len(base), 8)
			client := deltaClient(t, &rollingScriptService{run: func(stream pb.FileSyncService_ReadRollingDeltaServer, _ *pb.RollingDeltaRequest, blocks []*pb.RollingBlock) error {
				if err := os.WriteFile(filepath.Join(f.dir, "file"), local, 0644); err != nil {
					return err
				}
				for offset := 0; offset < len(want); offset += defaultBlockSize {
					chunk := &pb.RollingDeltaChunk{Offset: int64(offset), Literal: want[offset : offset+defaultBlockSize]}
					if copyBasis {
						block := blocks[(offset/defaultBlockSize+1)%len(blocks)]
						chunk = &pb.RollingDeltaChunk{Offset: int64(offset), BasisOffset: block.Offset, Length: block.Length, Hash: block.Hash}
					}
					if err := stream.Send(chunk); err != nil {
						return err
					}
				}
				return nil
			}})
			if err := f.e.pull(context.Background(), client, remote, expected); err == nil {
				t.Fatal("overwrote concurrent local edit")
			}
			equalFile(t, f, "file", local)
			if copyBasis {
				// Aborted basis reads retain the private stage for retry, just
				// like other transient source changes. No frozen copy may leak.
				if _, err := os.Stat(filepath.Join(f.dir, rollingBasisName("file"))); !os.IsNotExist(err) {
					t.Fatalf("frozen basis leaked: %v", err)
				}
			} else {
				assertRollingClean(t, f)
			}
		})
	}
}

func TestRollingResumeRestartAndTamper(t *testing.T) {
	for _, tamper := range []bool{false, true} {
		t.Run(fmt.Sprintf("tamper=%v", tamper), func(t *testing.T) {
			a, b := newFixture(t), newFixture(t)
			serve(t, a)
			base := rollingTestBytes(12*defaultBlockSize, 9)
			write(t, a, "file", base)
			pull(t, b, a)
			// Moving the final block first makes later copies depend on bytes
			// whose old offsets have already been overwritten in the stage.
			want := append(append([]byte{}, base[len(base)-defaultBlockSize:]...), base[:len(base)-defaultBlockSize]...)
			write(t, a, "file", want)
			expected, remote := copyEntry(b.e.files["file"]), copyEntry(a.e.files["file"])
			client := deltaClient(t, &rollingScriptService{run: func(stream pb.FileSyncService_ReadRollingDeltaServer, _ *pb.RollingDeltaRequest, blocks []*pb.RollingBlock) error {
				for offset, index := range []int{len(blocks) - 1, 0} {
					block := blocks[index]
					if err := stream.Send(&pb.RollingDeltaChunk{Offset: int64(offset * defaultBlockSize), BasisOffset: block.Offset, Length: block.Length, Hash: block.Hash}); err != nil {
						return err
					}
				}
				return status.Error(codes.Unavailable, "test disconnect")
			}})
			if err := b.e.pull(context.Background(), client, remote, expected); status.Code(err) != codes.Unavailable {
				t.Fatalf("interruption: %v", err)
			}
			equalFile(t, b, "file", base)
			partial, err := os.ReadFile(filepath.Join(b.dir, resumeName("file")))
			if err != nil || len(partial) < 2*defaultBlockSize || !bytes.Equal(partial[:2*defaultBlockSize], want[:2*defaultBlockSize]) {
				t.Fatalf("partial transfer not retained: %v", err)
			}
			if err := b.e.Close(); err != nil {
				t.Fatal(err)
			}
			if tamper {
				partial[2*defaultBlockSize+31] ^= 0xff
				if err := os.WriteFile(filepath.Join(b.dir, resumeName("file")), partial, 0600); err != nil {
					t.Fatal(err)
				}
			}
			// Simulate a crash leaving an obsolete frozen basis. A new attempt
			// must replace it rather than trusting bytes from the earlier run.
			if err := os.WriteFile(filepath.Join(b.dir, rollingBasisName("file")), []byte("obsolete basis"), 0600); err != nil {
				t.Fatal(err)
			}
			// The receiver may safely reuse only hashes recomputed from the
			// actual partial bytes, even when the advertised revision advances.
			want = append(want, rollingTestBytes(173, 10)...)
			write(t, a, "file", want)
			b.e, err = NewEngine(b.dir, b.state, WithTransferLimits(2, 0, 0))
			if err != nil {
				t.Fatal(err)
			}
			before := a.e.Metrics().PayloadSent
			pull(t, b, a)
			equalFile(t, b, "file", want)
			if payload := a.e.Metrics().PayloadSent - before; payload > 3*defaultBlockSize {
				t.Fatalf("resume resent %d bytes", payload)
			}
			assertRollingClean(t, b)
		})
	}
}

func TestRollingRejectsMalformedRequests(t *testing.T) {
	a := newFixture(t)
	client := serve(t, a)
	write(t, a, "file", rollingTestBytes(4096, 11))
	entry := copyEntry(a.e.files["file"])
	for name, header := range map[string]*pb.RollingDeltaRequest{
		"missing file":         {BlockSize: 1024, BasisSize: 4096},
		"zero block size":      {File: entry, BasisSize: 4096},
		"small block size":     {File: entry, BlockSize: 512, BasisSize: 4096},
		"large block size":     {File: entry, BlockSize: 2 * 1024 * 1024, BasisSize: 4096},
		"negative basis size":  {File: entry, BlockSize: 1024, BasisSize: -1},
		"excessive basis size": {File: entry, BlockSize: 1024, BasisSize: 1024*maxRollingBlocks + 1},
		"signatures in header": {File: entry, BlockSize: 1024, BasisSize: 4096, Basis: []*pb.RollingBlock{{Length: 1024, Hash: make([]byte, 32)}}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			stream, err := client.ReadRollingDelta(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := stream.Send(header); err != nil {
				t.Fatal(err)
			}
			stream.CloseSend()
			if _, err := stream.Recv(); status.Code(err) != codes.InvalidArgument {
				t.Fatalf("invalid header: %v", err)
			}
		})
	}
	valid := func() *pb.RollingBlock { return &pb.RollingBlock{Length: 1024, Hash: make([]byte, sha256.Size)} }
	tooMany := make([]*pb.RollingBlock, hashBatchSize+1)
	for i := range tooMany {
		tooMany[i] = valid()
	}
	for name, req := range map[string]*pb.RollingDeltaRequest{
		"second header":       {File: entry},
		"second basis size":   {BasisSize: 4096},
		"large batch":         {Basis: tooMany},
		"negative offset":     {Basis: []*pb.RollingBlock{{Offset: -1024, Length: 1024, Hash: make([]byte, 32)}}},
		"unaligned offset":    {Basis: []*pb.RollingBlock{{Offset: 1, Length: 1024, Hash: make([]byte, 32)}}},
		"outside basis":       {Basis: []*pb.RollingBlock{{Offset: 4096, Length: 1024, Hash: make([]byte, 32)}}},
		"zero length":         {Basis: []*pb.RollingBlock{{Hash: make([]byte, 32)}}},
		"negative length":     {Basis: []*pb.RollingBlock{{Length: -1, Hash: make([]byte, 32)}}},
		"large length":        {Basis: []*pb.RollingBlock{{Length: 1025, Hash: make([]byte, 32)}}},
		"invalid short block": {Basis: []*pb.RollingBlock{{Length: 1000, Hash: make([]byte, 32)}}},
		"short hash":          {Basis: []*pb.RollingBlock{{Length: 1024, Hash: []byte("bad")}}},
		"duplicate block":     {Basis: []*pb.RollingBlock{valid(), valid()}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			stream, err := client.ReadRollingDelta(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := stream.Send(&pb.RollingDeltaRequest{File: entry, BlockSize: 1024, BasisSize: 4096}); err != nil {
				t.Fatal(err)
			}
			ready, err := stream.Recv()
			if err != nil || !ready.Ready || len(ready.Literal) != 0 || ready.Length != 0 {
				t.Fatalf("readiness: %v %v", ready, err)
			}
			if err := stream.Send(req); err != nil {
				t.Fatal(err)
			}
			stream.CloseSend()
			if _, err := stream.Recv(); status.Code(err) != codes.InvalidArgument {
				t.Fatalf("invalid basis: %v", err)
			}
		})
	}
}

func TestRollingFrozenBasisCleanedOnFailure(t *testing.T) {
	for _, code := range []codes.Code{codes.Unavailable, codes.InvalidArgument} {
		t.Run(code.String(), func(t *testing.T) {
			f := newFixture(t)
			base := rollingTestBytes(3*defaultBlockSize, 14)
			write(t, f, "file", base)
			expected := copyEntry(f.e.files["file"])
			remote := rollingSuccessor(expected, append([]byte("new"), base...))
			stage, _, _, err := f.e.resumeStage("file")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := stage.Write(base); err != nil {
				stage.Close()
				t.Fatal(err)
			}
			if err := stage.Close(); err != nil {
				t.Fatal(err)
			}
			client := deltaClient(t, &rollingScriptService{run: func(_ pb.FileSyncService_ReadRollingDeltaServer, _ *pb.RollingDeltaRequest, _ []*pb.RollingBlock) error {
				if _, err := os.Stat(filepath.Join(f.dir, rollingBasisName("file"))); err != nil {
					return fmt.Errorf("missing frozen basis during resumed transfer: %w", err)
				}
				return status.Error(code, "test interrupted resumed transfer")
			}})
			if err := f.e.pull(context.Background(), client, remote, expected); status.Code(err) != code {
				t.Fatalf("expected %v, got %v", code, err)
			}
			equalFile(t, f, "file", base)
			if _, err := os.Stat(filepath.Join(f.dir, rollingBasisName("file"))); !os.IsNotExist(err) {
				t.Fatalf("frozen basis leaked after failure: %v", err)
			}
			if code == codes.Unavailable {
				if _, err := os.Stat(filepath.Join(f.dir, resumeName("file"))); err != nil {
					t.Fatalf("recoverable stage was discarded: %v", err)
				}
			} else {
				assertRollingClean(t, f)
			}
		})
	}
}

func TestRollingChecksFinalHashAndCoverage(t *testing.T) {
	for _, mode := range []string{"wrong content", "incomplete", "duplicate output"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			base := rollingTestBytes(3*defaultBlockSize, 12)
			want := rollingTestBytes(len(base), 13)
			write(t, f, "file", base)
			expected := copyEntry(f.e.files["file"])
			remote := rollingSuccessor(expected, want)
			client := deltaClient(t, &rollingScriptService{run: func(stream pb.FileSyncService_ReadRollingDeltaServer, _ *pb.RollingDeltaRequest, _ []*pb.RollingBlock) error {
				content := want
				if mode == "wrong content" {
					content = base
				}
				end := len(content)
				if mode == "incomplete" {
					end -= defaultBlockSize
				}
				for offset := 0; offset < end; offset += defaultBlockSize {
					if err := stream.Send(&pb.RollingDeltaChunk{Offset: int64(offset), Literal: content[offset : offset+defaultBlockSize]}); err != nil {
						return err
					}
				}
				if mode == "duplicate output" {
					return stream.Send(&pb.RollingDeltaChunk{Literal: content[:defaultBlockSize]})
				}
				return nil
			}})
			if err := f.e.pull(context.Background(), client, remote, expected); err == nil {
				t.Fatal("accepted invalid target")
			}
			equalFile(t, f, "file", base)
			assertRollingClean(t, f)
		})
	}
}

type rollingProbeClient struct {
	pb.FileSyncServiceClient
	rollingCalls atomic.Int64
	fixedCalls   atomic.Int64
	rejectFixed  bool
}

func (c *rollingProbeClient) ReadRollingDelta(ctx context.Context, opts ...grpc.CallOption) (pb.FileSyncService_ReadRollingDeltaClient, error) {
	c.rollingCalls.Add(1)
	if c.FileSyncServiceClient == nil {
		return nil, status.Error(codes.Unimplemented, "test observed unexpected rolling call")
	}
	return c.FileSyncServiceClient.ReadRollingDelta(ctx, opts...)
}

func (c *rollingProbeClient) ReadDelta(ctx context.Context, opts ...grpc.CallOption) (pb.FileSyncService_ReadDeltaClient, error) {
	c.fixedCalls.Add(1)
	if c.rejectFixed {
		return nil, status.Error(codes.FailedPrecondition, "test observed fixed-delta fallback")
	}
	return c.FileSyncServiceClient.ReadDelta(ctx, opts...)
}

type rollingReadyService struct {
	pb.UnimplementedFileSyncServiceServer
	ready *pb.RollingDeltaChunk
}

func (s *rollingReadyService) ReadRollingDelta(stream pb.FileSyncService_ReadRollingDeltaServer) error {
	if _, err := stream.Recv(); err != nil {
		return err
	}
	if err := stream.Send(s.ready); err != nil {
		return err
	}
	return status.Error(codes.Unavailable, "test ended after acknowledgement")
}

func TestRollingRejectsMalformedReadyBeforeReadingBasis(t *testing.T) {
	for name, ready := range map[string]*pb.RollingDeltaChunk{
		"not ready":     {},
		"output offset": {Ready: true, Offset: 1},
		"literal":       {Ready: true, Literal: []byte("unexpected")},
		"basis offset":  {Ready: true, BasisOffset: 1},
		"copy length":   {Ready: true, Length: 1},
		"copy hash":     {Ready: true, Hash: make([]byte, sha256.Size)},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			base := rollingTestBytes(2*defaultBlockSize, 15)
			write(t, f, "file", base)
			expected := copyEntry(f.e.files["file"])
			remote := rollingSuccessor(expected, append([]byte("new"), base...))
			client := &rollingProbeClient{FileSyncServiceClient: deltaClient(t, &rollingReadyService{ready: ready}), rejectFixed: true}
			before := f.e.Metrics()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := f.e.pull(ctx, client, remote, expected); err == nil || status.Code(err) == codes.Unavailable || status.Code(err) == codes.FailedPrecondition {
				t.Fatalf("did not immediately reject malformed acknowledgement: %v", err)
			}
			if client.rollingCalls.Load() != 1 || client.fixedCalls.Load() != 0 {
				t.Fatalf("unexpected negotiation rolling=%d fixed=%d", client.rollingCalls.Load(), client.fixedCalls.Load())
			}
			after := f.e.Metrics()
			if after.BasisRead != before.BasisRead || after.StageWrite != before.StageWrite {
				t.Fatal("read/seeded basis before a valid acknowledgement")
			}
			equalFile(t, f, "file", base)
			assertRollingClean(t, f)
		})
	}
}

func TestRollingBoundedSnapshotAndChangedSource(t *testing.T) {
	for _, change := range []string{"later append", "rewrite", "shrink"} {
		t.Run(change, func(t *testing.T) {
			a, b := newFixture(t), newFixture(t)
			serve(t, a)
			base := rollingTestBytes(2*defaultBlockSize, 16)
			write(t, a, "file", base)
			pull(t, b, a)
			prefix := append(append([]byte{}, base...), rollingTestBytes(8193, 17)...)
			write(t, a, "file", prefix)
			advertised, expected := copyEntry(a.e.files["file"]), copyEntry(b.e.files["file"])
			latest := append(append([]byte{}, prefix...), rollingTestBytes(defaultBlockSize, 18)...)
			if change == "rewrite" {
				latest = rollingTestBytes(len(prefix), 19)
			}
			if change == "shrink" {
				latest = base[:defaultBlockSize]
			}
			write(t, a, "file", latest)
			client := &rollingProbeClient{FileSyncServiceClient: a.client, rejectFixed: true}
			before := a.e.Metrics()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			err := b.e.pull(ctx, client, advertised, expected)
			if client.rollingCalls.Load() != 1 || client.fixedCalls.Load() != 0 {
				t.Fatalf("did not use rolling protocol: rolling=%d fixed=%d", client.rollingCalls.Load(), client.fixedCalls.Load())
			}
			if change == "later append" {
				if err != nil {
					t.Fatal(err)
				}
				equalFile(t, b, "file", prefix)
				after := a.e.Metrics()
				if after.SourceRead-before.SourceRead != int64(len(prefix)) || after.PayloadSent-before.PayloadSent != 8193 {
					t.Fatalf("did not read exactly the advertised prefix: source=%d payload=%d", after.SourceRead-before.SourceRead, after.PayloadSent-before.PayloadSent)
				}
				assertRollingClean(t, b)
			} else {
				if status.Code(err) != codes.Aborted {
					t.Fatalf("changed source should abort: %v", err)
				}
				equalFile(t, b, "file", base)
			}
			pull(t, b, a)
			equalFile(t, b, "file", latest)
			assertRollingClean(t, b)
		})
	}
}

func TestRollingIndexLimitFallsBackBeforeHashing(t *testing.T) {
	f := newFixture(t)
	base := rollingTestBytes(1024, 20)
	write(t, f, "file", base)
	expected := copyEntry(f.e.files["file"])
	remote := rollingSuccessor(expected, rollingTestBytes(2*defaultBlockSize, 21))
	// A sparse file tests the production 16 GiB index boundary without reading
	// or allocating that content. Stop at the fixed RPC entry point, before its
	// separate basis preparation or apply-time refresh can inspect this file.
	size := int64(defaultBlockSize)*maxRollingBlocks + 1
	if err := os.Truncate(filepath.Join(f.dir, "file"), size); err != nil {
		t.Fatal(err)
	}
	client := &rollingProbeClient{rejectFixed: true}
	before := f.e.Metrics()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := f.e.pull(ctx, client, remote, expected); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("did not reach fixed fallback: %v", err)
	}
	if client.rollingCalls.Load() != 0 || client.fixedCalls.Load() != 1 {
		t.Fatalf("index cap negotiation rolling=%d fixed=%d", client.rollingCalls.Load(), client.fixedCalls.Load())
	}
	after := f.e.Metrics()
	if after.BasisRead != before.BasisRead || after.StageWrite != before.StageWrite || after.ScanRead != before.ScanRead {
		t.Fatal("read or staged oversized basis before fallback")
	}
	info, err := os.Stat(filepath.Join(f.dir, "file"))
	if err != nil || info.Size() != size {
		t.Fatalf("oversized basis was modified: %v", err)
	}
	assertRollingClean(t, f)
}

func TestRollingSmallTargetSkipsRollingIndex(t *testing.T) {
	for _, size := range []int{0, 1027} {
		t.Run(fmt.Sprintf("target=%d", size), func(t *testing.T) {
			f := newFixture(t)
			base := rollingTestBytes(1024, 22)
			write(t, f, "file", base)
			expected := copyEntry(f.e.files["file"])
			remote := rollingSuccessor(expected, rollingTestBytes(size, 23))
			// Keep the basis below the index cap: only the short target can
			// select this fast path. Fixed delta can hash its clipped prefix.
			if err := os.Truncate(filepath.Join(f.dir, "file"), 8*defaultBlockSize); err != nil {
				t.Fatal(err)
			}
			client := &rollingProbeClient{rejectFixed: true}
			before := f.e.Metrics()
			if err := f.e.pull(context.Background(), client, remote, expected); status.Code(err) != codes.FailedPrecondition {
				t.Fatalf("did not reach fixed fallback: %v", err)
			}
			if client.rollingCalls.Load() != 0 || client.fixedCalls.Load() != 1 {
				t.Fatalf("short target negotiation rolling=%d fixed=%d", client.rollingCalls.Load(), client.fixedCalls.Load())
			}
			after := f.e.Metrics()
			if after.BasisRead != before.BasisRead || after.StageWrite != before.StageWrite {
				t.Fatal("prepared rolling basis for a target smaller than one block")
			}
			assertRollingClean(t, f)
		})
	}
}
