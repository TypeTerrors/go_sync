package servers

import (
	"context"
	"fmt"
	"io"
	"os"

	pb "github.com/TypeTerrors/go_sync/proto"
	"github.com/charmbracelet/log"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ReadAppend serves only a bounded suffix. It does not infer that the file is
// append-only or authenticate the skipped prefix. The receiver must validate
// the complete reconstructed snapshot against the advertised SHA-256, and use
// normal delta matching if that optimistic reconstruction does not match.
func (s *Service) ReadAppend(req *pb.AppendRequest, stream pb.FileSyncService_ReadAppendServer) error {
	if req == nil {
		return status.Error(codes.InvalidArgument, "missing append request")
	}
	if err := validateEntry(req.File); err != nil {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	entry := req.File
	if entry.IsDeleted || entry.IsDirectory || req.Offset <= 0 || req.Offset >= entry.FileSize || req.BlockSize < 1024 || req.BlockSize > 1<<20 {
		return status.Error(codes.InvalidArgument, "invalid append range or block size")
	}
	if excluded, err := s.Engine.excluded(entry.FileName, false); err != nil {
		return err
	} else if excluded {
		return status.Error(codes.PermissionDenied, "excluded path")
	}
	if err := s.Engine.checkLocalPath(entry.FileName); err != nil {
		return status.Error(codes.FailedPrecondition, err.Error())
	}
	release, err := s.Engine.acquireTransfer(stream.Context(), true)
	if err != nil {
		return err
	}
	defer release()
	s.Engine.mu.Lock()
	current := sameVersion(entry, s.Engine.files[entry.FileName])
	s.Engine.mu.Unlock()
	if !current {
		// The existing delta protocols can still serve a verified earlier
		// prefix while a writer appends. Decline cheaply rather than guessing
		// whether the newly scanned source revision preserves this one.
		return status.Error(codes.FailedPrecondition, "append snapshot no longer current; use delta")
	}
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
	if _, err := file.Seek(req.Offset, io.SeekStart); err != nil {
		return err
	}
	if err := stream.Send(&pb.FileChunk{Offset: req.Offset}); err != nil {
		return err
	}
	buf := make([]byte, int(req.BlockSize))
	var sent int64
	for offset := req.Offset; offset < entry.FileSize; {
		if err := stream.Context().Err(); err != nil {
			return err
		}
		length := min(req.BlockSize, entry.FileSize-offset)
		n, err := io.ReadFull(file, buf[:length])
		s.Engine.metrics.SourceRead.Add(int64(n))
		if err != nil {
			return status.Error(codes.Aborted, "source changed during suffix read")
		}
		if err := s.Engine.limits.waitBandwidth(stream.Context(), length); err != nil {
			return err
		}
		if err := stream.Send(&pb.FileChunk{Offset: offset, ChunkData: buf[:n]}); err != nil {
			return err
		}
		s.Engine.metrics.PayloadSent.Add(length)
		sent += length
		offset += length
		if quantum := s.Engine.limits.payloadQuantum(req.BlockSize); quantum > 0 && sent >= quantum && offset < entry.FileSize {
			return status.Error(codes.Aborted, "transfer quantum reached; resume next pass")
		}
	}
	// Like the other transport counters, this records an attempt, not a
	// committed replica. Only the receiver's complete hash confirms reuse.
	s.Engine.metrics.Reused.Add(req.Offset)
	log.Debugf("Delta %s: sent_bytes=%d reused_bytes=%d mode=append-candidate", entry.FileName, sent, req.Offset)
	return nil
}

func (e *Engine) receiveAppend(ctx context.Context, client pb.FileSyncServiceClient, entry, expected *pb.FileEntry, temp *os.File) error {
	if expected == nil || expected.IsDeleted || expected.IsDirectory || expected.FileSize <= 0 || expected.FileSize >= entry.FileSize || expected.Origin != entry.Origin || compare(entry, expected) != after {
		return status.Error(codes.Unimplemented, "not same-origin causal growth")
	}
	size := e.BlockSize
	if size == 0 {
		size = defaultBlockSize
	}
	if size < 1024 || size > 1<<20 {
		return fmt.Errorf("invalid local block size")
	}
	// Only the live, expected-length file is a candidate. A retained file or a
	// preallocated resume stage is not evidence of a contiguous old prefix.
	basis, err := regularBasis(e.root.Open(entry.FileName))
	if err != nil {
		return status.Error(codes.Unimplemented, "no live append basis")
	}
	defer basis.Close()
	info, err := basis.Stat()
	if err != nil {
		return err
	}
	if info.Size() != expected.FileSize {
		return status.Error(codes.Unimplemented, "local append basis changed size")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := client.ReadAppend(ctx, &pb.AppendRequest{File: entry, Offset: expected.FileSize, BlockSize: int64(size)})
	if err == nil {
		var ready *pb.FileChunk
		ready, err = stream.Recv()
		if err == nil && (ready.Offset != expected.FileSize || len(ready.ChunkData) != 0) {
			return fmt.Errorf("invalid append acknowledgement")
		}
	}
	if err != nil {
		if status.Code(err) == codes.FailedPrecondition {
			return status.Error(codes.Unimplemented, "append snapshot unavailable; use delta")
		}
		return err
	}
	// Do not read/copy a large prefix until the peer has accepted this RPC.
	if err := temp.Truncate(0); err != nil {
		return err
	}
	buf := make([]byte, size)
	if cloneFile(temp, basis) {
		e.metrics.ReflinkBytes.Add(info.Size())
	} else {
		for offset := int64(0); offset < expected.FileSize; {
			if err := ctx.Err(); err != nil {
				return err
			}
			length := min(int64(size), expected.FileSize-offset)
			n, err := basis.ReadAt(buf[:length], offset)
			e.metrics.BasisRead.Add(int64(n))
			if err != nil {
				return status.Error(codes.Aborted, "local basis changed during append seeding")
			}
			written, err := temp.WriteAt(buf[:n], offset)
			e.metrics.StageWrite.Add(int64(written))
			if err != nil {
				return err
			}
			offset += int64(n)
		}
	}
	// A live basis might have grown before a reflink. Keep only the requested
	// old prefix; never use its current file size as transfer progress.
	if err := temp.Truncate(expected.FileSize); err != nil {
		return err
	}
	var next = expected.FileSize
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			if next != entry.FileSize {
				return fmt.Errorf("incomplete append transfer")
			}
			return nil
		}
		if err != nil {
			if status.Code(err) == codes.Unimplemented {
				// Capability negotiation has finished. Do not disguise a broken
				// accepted stream as an older peer and start another protocol.
				return fmt.Errorf("append stream failed after acknowledgement: %v", err)
			}
			return err
		}
		n := int64(len(chunk.ChunkData))
		e.metrics.PayloadReceived.Add(n)
		e.addProgress(entry.FileName, n)
		if chunk.Offset != next || n == 0 || n > int64(size) || n > entry.FileSize-next {
			return fmt.Errorf("invalid append chunk offset or length")
		}
		written, err := temp.WriteAt(chunk.ChunkData, next)
		e.metrics.StageWrite.Add(int64(written))
		if err != nil {
			return err
		}
		next += n
	}
}
