package servers

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"testing"
)

func rollingSignatures(data []byte, blockSize int) []rollingBlock {
	var result []rollingBlock
	for offset := 0; offset < len(data); offset += blockSize {
		block := data[offset:min(offset+blockSize, len(data))]
		result = append(result, rollingBlock{Offset: int64(offset), Length: int64(len(block)), Weak: weakChecksum(block), Hash: sha256.Sum256(block)})
	}
	return result
}

func rollingRandom(size int) []byte {
	result := make([]byte, size)
	rand.New(rand.NewSource(7103)).Read(result)
	return result
}

func runRolling(t *testing.T, basis, source []byte, blockSize int, blocks []rollingBlock) ([]rollingOp, int) {
	t.Helper()
	var output []byte
	var ops []rollingOp
	payload := 0
	err := matchRolling(context.Background(), bytes.NewReader(source), int64(len(source)), blockSize, blocks, func(op rollingOp) error {
		if op.Offset != int64(len(output)) {
			t.Fatalf("noncontiguous operation: offset=%d output=%d", op.Offset, len(output))
		}
		if op.Block != nil {
			block := *op.Block
			if len(op.Data) != 0 || block.Offset < 0 || block.Length <= 0 || block.Offset > int64(len(basis))-block.Length {
				t.Fatalf("invalid copy: %+v", op)
			}
			data := basis[block.Offset : block.Offset+block.Length]
			if sha256.Sum256(data) != block.Hash {
				t.Fatal("copy references an incorrect strong signature")
			}
			output = append(output, data...)
			op.Block = &block
		} else {
			if len(op.Data) == 0 || len(op.Data) > blockSize {
				t.Fatalf("invalid literal length: %d", len(op.Data))
			}
			payload += len(op.Data)
			output = append(output, op.Data...)
			op.Data = bytes.Clone(op.Data)
		}
		ops = append(ops, op)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(output, source) {
		t.Fatalf("reconstructed bytes differ: got %d bytes, want %d", len(output), len(source))
	}
	return ops, payload
}

func TestRollingMatcherWeakChecksumAndSlidingWindow(t *testing.T) {
	if got := weakChecksum([]byte{1, 2, 3}); got != 6|10<<16 {
		t.Fatalf("weak checksum=%x", got)
	}
	data := rollingRandom(4096)
	const blockSize = 67 // Exercise wraparound without power-of-two assumptions.
	w := rollingWindow{reader: bufio.NewReader(bytes.NewReader(data)), data: make([]byte, blockSize), unread: int64(len(data))}
	if err := w.fill(); err != nil {
		t.Fatal(err)
	}
	for offset := 0; offset+blockSize <= len(data); offset++ {
		if w.weak != weakChecksum(data[offset:offset+blockSize]) || w.hash(blockSize) != sha256.Sum256(data[offset:offset+blockSize]) {
			t.Fatalf("incorrect rolling window at %d", offset)
		}
		if err := w.consume(1); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRollingMatcherReusesShiftedContent(t *testing.T) {
	const blockSize = 1024
	basis := rollingRandom(64 * blockSize)
	insert := []byte("inserted bytes: <not a full block>")
	for _, offset := range []int{0, 7*blockSize + 119, len(basis)} {
		t.Run(fmt.Sprintf("insert-%d", offset), func(t *testing.T) {
			source := append(bytes.Clone(basis[:offset]), insert...)
			source = append(source, basis[offset:]...)
			_, payload := runRolling(t, basis, source, blockSize, rollingSignatures(basis, blockSize))
			if payload > blockSize+len(insert) {
				t.Fatalf("insertion transferred %d bytes; expected at most one unmatched block plus %d inserted bytes", payload, len(insert))
			}
		})
	}
	for _, offset := range []int{0, 11*blockSize + 79} {
		t.Run(fmt.Sprintf("delete-%d", offset), func(t *testing.T) {
			const removed = 41
			source := append(bytes.Clone(basis[:offset]), basis[offset+removed:]...)
			_, payload := runRolling(t, basis, source, blockSize, rollingSignatures(basis, blockSize))
			if payload > blockSize-removed {
				t.Fatalf("deletion transferred %d bytes", payload)
			}
		})
	}
}

func TestRollingMatcherCyclicMovesAndRepeatedBlocks(t *testing.T) {
	const blockSize = 1024
	basis := rollingRandom(4 * blockSize)
	source := append(bytes.Clone(basis[2*blockSize:]), basis[:2*blockSize]...)
	_, payload := runRolling(t, basis, source, blockSize, rollingSignatures(basis, blockSize))
	if payload != 0 {
		t.Fatalf("whole-block cyclic move sent %d bytes", payload)
	}

	basis = bytes.Repeat(rollingRandom(blockSize), 8)
	blocks := rollingSignatures(basis, blockSize)
	for i, j := 0, len(blocks)-1; i < j; i, j = i+1, j-1 {
		blocks[i], blocks[j] = blocks[j], blocks[i]
	}
	ops, payload := runRolling(t, basis, basis, blockSize, blocks)
	if payload != 0 {
		t.Fatal("identical content sent literals")
	}
	for _, op := range ops {
		if op.Block.Offset != op.Offset {
			t.Fatal("did not prefer the same-offset block")
		}
	}
	source = append([]byte{'!'}, basis...)
	ops, payload = runRolling(t, basis, source, blockSize, blocks)
	if payload != 1 {
		t.Fatalf("prefix insertion sent %d bytes", payload)
	}
	for _, op := range ops {
		if op.Block != nil && op.Block.Offset != 0 {
			t.Fatal("alternate equal blocks did not choose the smallest offset")
		}
	}
}

func TestRollingMatcherPeriodicWeakCollisions(t *testing.T) {
	const blockSize = 64 << 10
	basis := bytes.Repeat([]byte("abcdefgh"), 12*blockSize/8)
	blocks := rollingSignatures(basis, blockSize)
	for _, edit := range []string{"overwrite", "prefix", "middle"} {
		t.Run(edit, func(t *testing.T) {
			var source []byte
			switch edit {
			case "overwrite":
				source = bytes.Clone(basis)
				source[blockSize+113] = 'X'
			case "prefix":
				source = append([]byte{'X'}, basis...)
			case "middle":
				offset := blockSize + 113
				source = append(bytes.Clone(basis[:offset]), 'X')
				source = append(source, basis[offset:]...)
			}
			_, payload := runRolling(t, basis, source, blockSize, blocks)
			if payload > blockSize+1 {
				t.Fatalf("periodic %s resent %d bytes; expected at most one block plus inserted byte", edit, payload)
			}
		})
	}
	// This deliberately exceeds the bounded sliding-hash budget. An overwrite
	// must still recover at the next original boundary instead of remaining in
	// the same wrong phase for the rest of the file.
	period := rollingRandom(1024)
	// Make the average byte value integral so every rotation has the same weak
	// checksum when repeated to a 64 KiB block.
	for i := range period {
		period[i] &= 0x7f
	}
	for i := 0; i < len(period)/2; i++ {
		period[len(period)-1-i] = 254 - period[i]
	}
	basis = bytes.Repeat(period, 12*blockSize/len(period))
	source := bytes.Clone(basis)
	source[blockSize+113] = 255
	_, payload := runRolling(t, basis, source, blockSize, rollingSignatures(basis, blockSize))
	if payload > 2*blockSize {
		t.Fatalf("collision budget lost fixed-offset fallback: %d literal bytes", payload)
	}
}

func TestRollingMatcherRandomEdits(t *testing.T) {
	rng := rand.New(rand.NewSource(51485))
	for trial := 0; trial < 150; trial++ {
		blockSize := 17 + rng.Intn(111)
		basis := make([]byte, rng.Intn(32*blockSize))
		rng.Read(basis)
		source := bytes.Clone(basis)
		for edit := 0; edit < 5; edit++ {
			offset := rng.Intn(len(source) + 1)
			switch rng.Intn(3) {
			case 0:
				insert := make([]byte, rng.Intn(2*blockSize))
				rng.Read(insert)
				updated := append(bytes.Clone(source[:offset]), insert...)
				source = append(updated, source[offset:]...)
			case 1:
				length := rng.Intn(len(source) - offset + 1)
				source = append(source[:offset], source[offset+length:]...)
			case 2:
				source = append(bytes.Clone(source[offset:]), source[:offset]...)
			}
		}
		t.Run(fmt.Sprint(trial), func(t *testing.T) {
			runRolling(t, basis, source, blockSize, rollingSignatures(basis, blockSize))
		})
	}
}

func TestRollingMatcherShortSignaturesOnlyMatchAtOriginalOffset(t *testing.T) {
	const blockSize = 1024
	basis := rollingRandom(3*blockSize + 123)
	_, payload := runRolling(t, basis, basis, blockSize, rollingSignatures(basis, blockSize))
	if payload != 0 {
		t.Fatalf("unchanged short tail resent %d bytes", payload)
	}
	source := append(bytes.Clone(basis), []byte("appended")...)
	_, payload = runRolling(t, basis, source, blockSize, rollingSignatures(basis, blockSize))
	if payload != len("appended") {
		t.Fatalf("same-offset short block not reused: %d bytes", payload)
	}
	source = append([]byte{'!'}, basis...)
	_, payload = runRolling(t, basis, source, blockSize, rollingSignatures(basis, blockSize))
	if payload != 124 {
		t.Fatalf("shifted short tail must be literal: %d bytes", payload)
	}
	// A receiver may advertise the bounded prefix as a short signature when
	// the requested target is smaller than its existing full basis block.
	source = basis[:91]
	_, payload = runRolling(t, basis, source, blockSize, rollingSignatures(source, blockSize))
	if payload != 0 {
		t.Fatalf("short prefix truncation resent %d bytes", payload)
	}
	// Full and clipped signatures may advertise the same original offset.
	blocks := append(rollingSignatures(basis, blockSize), rollingSignatures(source, blockSize)...)
	_, payload = runRolling(t, basis, source, blockSize, blocks)
	if payload != 0 {
		t.Fatalf("full and clipped signatures lost truncation reuse: %d bytes", payload)
	}
	source = basis[:3*blockSize+91]
	blocks = rollingSignatures(basis, blockSize)
	blocks = append(blocks, rollingSignatures(source, blockSize)[3])
	_, payload = runRolling(t, basis, source, blockSize, blocks)
	if payload != 0 {
		t.Fatalf("two short tail signatures lost truncation reuse: %d bytes", payload)
	}
}

// The matcher checks cancellation on every search iteration. This context
// gives a weak-collision workload a block-proportional iteration budget: a
// naive strong hash at each byte would exceed it almost immediately.
type rollingBudgetContext struct {
	context.Context
	calls, limit int
}

func (c *rollingBudgetContext) Err() error {
	c.calls++
	if c.calls > c.limit {
		return context.Canceled
	}
	return nil
}

func TestRollingMatcherWeakCollisionBoundsStrongHashWork(t *testing.T) {
	const blockSize = 4096
	data := make([]byte, 128*blockSize)
	bad := rollingBlock{Length: blockSize, Weak: weakChecksum(data[:blockSize]), Hash: sha256.Sum256([]byte("incorrect strong hash"))}
	ctx := &rollingBudgetContext{Context: context.Background(), limit: (2*maxRollingStrongChecks+3)*len(data)/blockSize + 2*blockSize + 10}
	var output []byte
	err := matchRolling(ctx, bytes.NewReader(data), int64(len(data)), blockSize, []rollingBlock{bad}, func(op rollingOp) error {
		if op.Block != nil {
			t.Fatal("weak checksum was accepted without matching SHA-256")
		}
		if op.Offset != int64(len(output)) || len(op.Data) != blockSize {
			t.Fatal("false weak hit did not fall back to a bounded literal block")
		}
		output = append(output, op.Data...)
		return nil
	})
	if err != nil || !bytes.Equal(output, data) {
		t.Fatalf("collision fallback failed or exceeded its work budget: %v", err)
	}
}

func TestRollingMatcherBoundedReadAndFailurePropagation(t *testing.T) {
	const blockSize = 1024
	data := rollingRandom(4*blockSize + 91)
	for _, hasBasis := range []bool{false, true} {
		t.Run(fmt.Sprintf("basis-%v", hasBasis), func(t *testing.T) {
			var blocks []rollingBlock
			if hasBasis {
				blocks = rollingSignatures(data, blockSize)
			}
			reader := bytes.NewReader(append(bytes.Clone(data), []byte("later source append")...))
			if err := matchRolling(context.Background(), reader, int64(len(data)), blockSize, blocks, func(rollingOp) error { return nil }); err != nil {
				t.Fatal(err)
			}
			if reader.Len() != len("later source append") {
				t.Fatal("read beyond the requested bounded prefix")
			}
			err := matchRolling(context.Background(), bytes.NewReader(data[:len(data)-1]), int64(len(data)), blockSize, blocks, func(rollingOp) error { return nil })
			if !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("source shrink was not reported: %v", err)
			}
			stop := errors.New("stop sending")
			err = matchRolling(context.Background(), bytes.NewReader(data), int64(len(data)), blockSize, blocks, func(rollingOp) error { return stop })
			if !errors.Is(err, stop) {
				t.Fatalf("callback failure lost: %v", err)
			}
			for _, length := range []int{1, len(data)} {
				ctx, cancel := context.WithCancel(context.Background())
				err = matchRolling(ctx, bytes.NewReader(data), int64(length), blockSize, blocks, func(rollingOp) error { cancel(); return nil })
				cancel()
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("cancellation lost: %v", err)
				}
			}
		})
	}
}

func TestRollingMatcherEmptyAndMalformedInput(t *testing.T) {
	emit := func(rollingOp) error { t.Fatal("unexpected operation"); return nil }
	if err := matchRolling(context.Background(), bytes.NewReader(nil), 0, 1024, nil, emit); err != nil {
		t.Fatal(err)
	}
	for _, blocks := range [][]rollingBlock{
		{{Offset: -1, Length: 1024}}, {{Length: 0}}, {{Length: 1025}},
		{{Length: 1024}, {Length: 1024}},
		{{Length: 91}, {Length: 91}}, {{Offset: int64(^uint64(0) >> 1), Length: 1024}},
	} {
		if err := matchRolling(context.Background(), bytes.NewReader(nil), 0, 1024, blocks, emit); err == nil {
			t.Fatal("accepted malformed basis")
		}
	}
	for _, test := range []struct {
		size  int64
		block int
	}{{-1, 1024}, {0, 0}, {0, -1}} {
		if err := matchRolling(context.Background(), bytes.NewReader(nil), test.size, test.block, nil, emit); err == nil {
			t.Fatal("accepted malformed size")
		}
	}
}
