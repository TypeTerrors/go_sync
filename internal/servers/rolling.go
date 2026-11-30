package servers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"sync/atomic"

	pb "github.com/TypeTerrors/go_sync/proto"
	"github.com/charmbracelet/log"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Bound the additional rolling index. Larger bases keep the existing fixed
// delta path; batches alone would not bound a peer's accumulated signatures.
const maxRollingBlocks = 1 << 18

type rollingKey struct{ offset, length int64 }

type countedReader struct {
	io.Reader
	count *atomic.Int64
}

func (r countedReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.count.Add(int64(n))
	return n, err
}

func rollingBasisName(name string) string { return resumeName(name) + ".basis" }

// ReadRollingDelta is additive: the old fixed-offset RPC remains unchanged.
// A weak checksum only finds candidates; SHA-256 authorizes every reference,
// and both endpoints still verify the requested complete bounded snapshot.
func (s *Service) ReadRollingDelta(stream pb.FileSyncService_ReadRollingDeltaServer) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	if err = validateEntry(first.File); err != nil {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	entry, size := first.File, first.BlockSize
	if entry.IsDeleted || entry.IsDirectory || size < 1024 || size > 1<<20 || first.BasisSize < 0 || first.BasisSize > size*maxRollingBlocks || len(first.Basis) != 0 {
		return status.Error(codes.InvalidArgument, "invalid rolling delta header")
	}
	if excluded, err := s.Engine.excluded(entry.FileName, false); err != nil {
		return err
	} else if excluded {
		return status.Error(codes.PermissionDenied, "excluded path")
	}
	if err = s.Engine.checkLocalPath(entry.FileName); err != nil {
		return status.Error(codes.FailedPrecondition, err.Error())
	}
	release, err := s.Engine.acquireTransfer(stream.Context(), true)
	if err != nil {
		return err
	}
	defer release()
	file, err := s.Engine.root.Open(entry.FileName)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() < entry.FileSize {
		return status.Error(codes.Aborted, "source shrank or changed type")
	}
	if err = stream.Send(&pb.RollingDeltaChunk{Ready: true}); err != nil {
		return err
	}
	var blocks []rollingBlock
	seen := make(map[rollingKey]bool)
	last := int64(-1)
	for {
		req, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if req.File != nil || req.BlockSize != 0 || req.BasisSize != 0 || len(req.Basis) == 0 || len(req.Basis) > hashBatchSize {
			return status.Error(codes.InvalidArgument, "invalid rolling signature batch")
		}
		for _, b := range req.Basis {
			if b == nil || b.Offset < 0 || b.Offset >= first.BasisSize || b.Offset%size != 0 || b.Offset < last || b.Length <= 0 || b.Length > size || b.Length > first.BasisSize-b.Offset || len(b.Hash) != sha256.Size {
				return status.Error(codes.InvalidArgument, "invalid rolling basis block")
			}
			// Besides complete basis blocks/tail, allow the clipped target tail
			// at its original offset so prefix truncations keep zero payload.
			clipped := entry.FileSize < first.BasisSize && b.Offset == entry.FileSize/size*size && b.Length == entry.FileSize%size
			key := rollingKey{b.Offset, b.Length}
			if (b.Length != min(size, first.BasisSize-b.Offset) && !clipped) || seen[key] || len(blocks) >= maxRollingBlocks+1 {
				return status.Error(codes.InvalidArgument, "duplicate or excessive rolling basis block")
			}
			seen[key], last = true, b.Offset
			blocks = append(blocks, rollingBlock{Offset: b.Offset, Length: b.Length, Weak: b.Weak, Hash: [32]byte(b.Hash)})
		}
	}
	whole := sha256.New()
	reader := countedReader{io.TeeReader(io.LimitReader(file, entry.FileSize), whole), &s.Engine.metrics.SourceRead}
	var sent int64
	err = matchRolling(stream.Context(), reader, entry.FileSize, int(size), blocks, func(op rollingOp) error {
		chunk := &pb.RollingDeltaChunk{Offset: op.Offset}
		length := int64(len(op.Data))
		if op.Block != nil {
			length = op.Block.Length
			chunk.BasisOffset, chunk.Length, chunk.Hash = op.Block.Offset, length, op.Block.Hash[:]
		} else {
			if err := s.Engine.limits.waitBandwidth(stream.Context(), length); err != nil {
				return err
			}
			chunk.Literal = op.Data
		}
		if err := stream.Send(chunk); err != nil {
			return err
		}
		if op.Block != nil {
			s.Engine.metrics.Reused.Add(length)
		} else {
			sent += length
			s.Engine.metrics.PayloadSent.Add(length)
		}
		if quantum := s.Engine.limits.payloadQuantum(size); quantum > 0 && sent >= quantum && op.Offset+length < entry.FileSize {
			return status.Error(codes.Aborted, "transfer quantum reached; resume next pass")
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return status.Error(codes.Aborted, "source changed during transfer")
		}
		return err
	}
	if hex.EncodeToString(whole.Sum(nil)) != entry.Hash {
		return status.Error(codes.Aborted, "source prefix changed; retry a newer revision")
	}
	log.Debugf("Delta %s: sent_bytes=%d reused_bytes=%d mode=rolling", entry.FileName, sent, entry.FileSize-sent)
	return nil
}

// freezeRollingBasis isolates a resumed stage from shifted writes into that same
// stage. The deterministic private sidecar is bounded to one per pending path,
// removed on every return, and discarded/replaced after a process crash.
func (e *Engine) freezeRollingBasis(ctx context.Context, entry *pb.FileEntry, temp *os.File, size int64) (*os.File, error) {
	name := rollingBasisName(entry.FileName)
	if err := e.root.Remove(name); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	f, err := e.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if cloneFile(f, temp) {
		e.metrics.ReflinkBytes.Add(size)
		return f, nil
	}
	buf := make([]byte, defaultBlockSize)
	for offset := int64(0); offset < size; {
		if err = ctx.Err(); err != nil {
			break
		}
		length := min(int64(len(buf)), size-offset)
		var n int
		n, err = temp.ReadAt(buf[:length], offset)
		e.metrics.BasisRead.Add(int64(n))
		if err != nil {
			break
		}
		var written int
		written, err = f.WriteAt(buf[:n], offset)
		e.metrics.StageWrite.Add(int64(written))
		if err != nil {
			break
		}
		offset += int64(n)
	}
	if err != nil {
		f.Close()
		e.root.Remove(name)
		return nil, err
	}
	return f, nil
}

func (e *Engine) receiveRollingDelta(ctx context.Context, client pb.FileSyncServiceClient, entry *pb.FileEntry, temp *os.File, resumed bool) error {
	size := e.BlockSize
	if size == 0 {
		size = defaultBlockSize
	}
	if size < 1024 || size > 1<<20 {
		return fmt.Errorf("invalid local block size")
	}
	if entry.FileSize < int64(size) {
		// There is no full window to match at a shifted offset. In particular,
		// truncating a huge basis to an empty/tiny file must not hash that basis.
		return status.Error(codes.Unimplemented, "target below rolling block size")
	}
	// A cold transfer has no shifted data to reuse. Keep its existing cheap,
	// resumable path, including quantum retries before any live version exists.
	basis, err := e.openBasis(entry)
	if err != nil {
		return status.Error(codes.Unimplemented, "no rolling basis")
	}
	ownedBasis := basis
	frozen := false
	defer func() {
		if ownedBasis != nil {
			ownedBasis.Close()
		}
		if frozen {
			e.root.Remove(rollingBasisName(entry.FileName))
		}
	}()
	if resumed {
		ownedBasis.Close()
		ownedBasis = nil
		basis = temp // Borrowed: the caller owns the mutable stage.
	}
	info, err := basis.Stat()
	if err != nil {
		return err
	}
	if info.Size() == 0 || info.Size() > int64(size)*maxRollingBlocks {
		return status.Error(codes.Unimplemented, "basis outside rolling index limit")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := client.ReadRollingDelta(ctx)
	if err != nil {
		return err
	}
	if err = stream.Send(&pb.RollingDeltaRequest{File: entry, BlockSize: int64(size), BasisSize: info.Size()}); err != nil {
		return rollingSendError(stream, err)
	}
	ready, err := stream.Recv()
	if err != nil {
		return err
	}
	if !ready.Ready || ready.Offset != 0 || len(ready.Literal) != 0 || ready.BasisOffset != 0 || ready.Length != 0 || len(ready.Hash) != 0 {
		return fmt.Errorf("invalid rolling delta acknowledgement")
	}
	cloned := false
	if resumed {
		basis, err = e.freezeRollingBasis(ctx, entry, temp, info.Size())
		if err != nil {
			return err
		}
		ownedBasis, frozen = basis, true
	} else if err = temp.Truncate(0); err != nil {
		return err
	} else if cloneFile(temp, basis) {
		cloned = true
		e.metrics.ReflinkBytes.Add(info.Size())
	}

	known := make(map[rollingKey][32]byte)
	batch := make([]*pb.RollingBlock, 0, hashBatchSize)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := stream.Send(&pb.RollingDeltaRequest{Basis: batch})
		batch = nil
		if err != nil {
			return rollingSendError(stream, err)
		}
		return nil
	}
	add := func(offset int64, data []byte) error {
		hash := sha256.Sum256(data)
		length := int64(len(data))
		known[rollingKey{offset, length}] = hash
		batch = append(batch, &pb.RollingBlock{Offset: offset, Length: length, Weak: weakChecksum(data), Hash: hash[:]})
		if len(batch) == hashBatchSize {
			return flush()
		}
		return nil
	}
	buf := make([]byte, size)
	for offset := int64(0); offset < info.Size(); offset += int64(size) {
		if err = ctx.Err(); err != nil {
			return err
		}
		length := min(int64(size), info.Size()-offset)
		reader := basis
		if cloned {
			// Hash the actual seeded snapshot, even if the live basis changes.
			reader = temp
		}
		n, readErr := reader.ReadAt(buf[:length], offset)
		e.metrics.BasisRead.Add(int64(n))
		if readErr != nil {
			return status.Error(codes.Aborted, "local basis changed while hashing")
		}
		if !resumed && !cloned && offset < entry.FileSize {
			written, err := temp.WriteAt(buf[:min(length, entry.FileSize-offset)], offset)
			e.metrics.StageWrite.Add(int64(written))
			if err != nil {
				return err
			}
		}
		if err = add(offset, buf[:length]); err != nil {
			return err
		}
		if offset < entry.FileSize && entry.FileSize-offset < length {
			if err = add(offset, buf[:entry.FileSize-offset]); err != nil {
				return err
			}
		}
	}
	if err = flush(); err != nil {
		return err
	}
	if err = temp.Truncate(entry.FileSize); err != nil {
		return err
	}
	if err = stream.CloseSend(); err != nil {
		return rollingSendError(stream, err)
	}
	var next int64
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			if next != entry.FileSize {
				return fmt.Errorf("incomplete rolling delta")
			}
			return nil
		}
		if err != nil {
			return err
		}
		e.metrics.PayloadReceived.Add(int64(len(chunk.Literal)))
		e.addProgress(entry.FileName, int64(len(chunk.Literal)))
		if chunk.Ready || chunk.Offset != next {
			return fmt.Errorf("invalid rolling delta offset")
		}
		if len(chunk.Literal) > 0 {
			length := int64(len(chunk.Literal))
			if length > int64(size) || length > entry.FileSize-next || chunk.Length != 0 || chunk.BasisOffset != 0 || len(chunk.Hash) != 0 {
				return fmt.Errorf("invalid rolling literal")
			}
			written, err := temp.WriteAt(chunk.Literal, next)
			e.metrics.StageWrite.Add(int64(written))
			if err != nil {
				return err
			}
			next += length
			continue
		}
		length := chunk.Length
		hash, ok := known[rollingKey{chunk.BasisOffset, length}]
		if length <= 0 || length > int64(size) || length > entry.FileSize-next || !ok || !bytes.Equal(hash[:], chunk.Hash) {
			return fmt.Errorf("invalid rolling copy reference")
		}
		if chunk.BasisOffset != next {
			// This handle is separate from the output. A user can still edit a
			// live basis; recheck each shifted block, then recheck the entire
			// assembled file and local revision before atomic publication.
			n, err := basis.ReadAt(buf[:length], chunk.BasisOffset)
			e.metrics.BasisRead.Add(int64(n))
			if err != nil || sha256.Sum256(buf[:n]) != hash {
				return status.Error(codes.Aborted, "local basis changed during shifted copy")
			}
			written, err := temp.WriteAt(buf[:length], next)
			e.metrics.StageWrite.Add(int64(written))
			if err != nil {
				return err
			}
		}
		next += length
	}
}

func rollingSendError(stream pb.FileSyncService_ReadRollingDeltaClient, err error) error {
	if err == io.EOF {
		_, received := stream.Recv()
		if received != nil {
			return received
		}
	}
	return err
}
