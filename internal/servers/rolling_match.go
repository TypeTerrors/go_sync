package servers

import (
	"bufio"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"math"
	"sort"
)

// rollingBlock describes bytes in a receiver-side basis. Weak is
// only a search accelerator; SHA-256 must match before emitting a reference.
type rollingBlock struct {
	Offset int64
	Length int64
	Weak   uint32
	Hash   [32]byte
}

type rollingOp struct {
	Offset int64
	Data   []byte
	Block  *rollingBlock
}

// Repeated patterns can have identical weak checksums at several rotations.
// Try enough candidates to find common short periods, but cap expensive strong
// hashes per source block interval if a peer supplies adversarial signatures.
const maxRollingStrongChecks = 16

// weakChecksum is the rsync-style pair of 16-bit sums. Unlike Adler-32, its
// initial sum is zero and its modulus is 2^16, allowing cheap rolling updates.
func weakChecksum(data []byte) uint32 {
	var a, b uint32
	for _, v := range data {
		a += uint32(v)
		b += a
	}
	return a&0xffff | b<<16
}

// rollingWindow holds at most one source block. A buffered reader prevents a
// syscall per sliding byte; LimitedReader excludes subsequent source appends.
type rollingWindow struct {
	reader *bufio.Reader
	data   []byte
	head   int
	length int
	unread int64
	weak   uint32
}

func (w *rollingWindow) checksum(length int) uint32 {
	var a, b uint32
	first := min(length, len(w.data)-w.head)
	for _, segment := range [][]byte{w.data[w.head : w.head+first], w.data[:length-first]} {
		for _, v := range segment {
			a += uint32(v)
			b += a
		}
	}
	return a&0xffff | b<<16
}

func (w *rollingWindow) hash(length int) [32]byte {
	first := min(length, len(w.data)-w.head)
	if first == length {
		return sha256.Sum256(w.data[w.head : w.head+length])
	}
	h := sha256.New()
	h.Write(w.data[w.head : w.head+first])
	h.Write(w.data[:length-first])
	var result [32]byte
	h.Sum(result[:0])
	return result
}

func (w *rollingWindow) fill() error {
	for w.length < len(w.data) && w.unread > 0 {
		tail := (w.head + w.length) % len(w.data)
		n := min(len(w.data)-w.length, len(w.data)-tail, int(min(w.unread, int64(len(w.data)))))
		read, err := io.ReadFull(w.reader, w.data[tail:tail+n])
		w.length += read
		w.unread -= int64(read)
		if err != nil {
			return fmt.Errorf("source changed during rolling transfer: %w", err)
		}
	}
	w.weak = w.checksum(w.length)
	return nil
}

func (w *rollingWindow) consume(n int) error {
	oldLength, oldWeak, oldByte := w.length, w.weak, w.data[w.head]
	w.head = (w.head + n) % len(w.data)
	w.length -= n
	if n == 1 && oldLength == len(w.data) && w.unread > 0 {
		v, err := w.reader.ReadByte()
		if err != nil {
			return fmt.Errorf("source changed during rolling transfer: %w", err)
		}
		w.data[(w.head+w.length)%len(w.data)] = v
		w.length++
		w.unread--
		a := ((oldWeak & 0xffff) - uint32(oldByte) + uint32(v)) & 0xffff
		b := ((oldWeak >> 16) - uint32(oldLength)*uint32(oldByte) + a) & 0xffff
		w.weak = a | b<<16
		return nil
	}
	// Near EOF the window only shrinks. No full-block lookup can use its
	// checksum, and short signatures calculate their bounded prefix explicitly.
	if w.unread == 0 {
		return nil
	}
	return w.fill()
}

// matchRolling emits a contiguous reconstruction of exactly size source bytes.
// Literal data is borrowed until emit returns; references point into blocks.
// Full blocks can match at any source offset. Short signatures only match at
// their original offsets, retaining the same-offset tail/truncation fast path.
//
// Matching blocks advance a whole block; misses slide by one byte. Strong hash
// attempts are bounded per source block interval. On exhaustion, literal data
// advances to the next original block boundary, preserving the fixed-offset
// fallback without locking repetitive input into a misaligned search phase.
// This limits adversarial SHA-256 work to O(size), at the cost of potentially
// missing shifted matches in collision-heavy data. RAM is O(blockSize) plus
// the signature index; the source itself is never buffered in full.
func matchRolling(ctx context.Context, source io.Reader, size int64, blockSize int, blocks []rollingBlock, emit func(rollingOp) error) error {
	if size < 0 || blockSize <= 0 || source == nil || emit == nil {
		return fmt.Errorf("invalid rolling matcher input")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	type strongKey struct {
		weak uint32
		hash [32]byte
	}
	full := make(map[strongKey]*rollingBlock, len(blocks))
	weak := make(map[uint32]struct{}, len(blocks))
	aligned := make(map[int64]*rollingBlock, len(blocks))
	short := make(map[int64][]*rollingBlock)
	seenShort := make(map[struct{ offset, length int64 }]bool)
	for i := range blocks {
		if i%128 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		block := &blocks[i]
		if block.Offset < 0 || block.Length <= 0 || block.Length > int64(blockSize) || block.Offset > math.MaxInt64-block.Length {
			return fmt.Errorf("invalid rolling basis block")
		}
		if block.Length < int64(blockSize) {
			key := struct{ offset, length int64 }{block.Offset, block.Length}
			if seenShort[key] {
				return fmt.Errorf("duplicate rolling basis signature")
			}
			seenShort[key] = true
			short[block.Offset] = append(short[block.Offset], block)
			continue
		}
		if aligned[block.Offset] != nil {
			return fmt.Errorf("duplicate rolling basis signature")
		}
		aligned[block.Offset] = block
		weak[block.Weak] = struct{}{}
		key := strongKey{block.Weak, block.Hash}
		if previous := full[key]; previous == nil || block.Offset < previous.Offset {
			full[key] = block
		}
	}
	for _, tails := range short {
		// A partial basis tail and a shorter target-truncation signature may
		// share an offset. Reuse the longest matching prefix deterministically.
		sort.Slice(tails, func(i, j int) bool { return tails[i].Length > tails[j].Length })
	}
	if size == 0 {
		return nil
	}
	bounded := &io.LimitedReader{R: source, N: size}
	if len(blocks) == 0 {
		buffer := make([]byte, blockSize)
		for offset := int64(0); offset < size; {
			if err := ctx.Err(); err != nil {
				return err
			}
			n := int(min(int64(blockSize), size-offset))
			if _, err := io.ReadFull(bounded, buffer[:n]); err != nil {
				return fmt.Errorf("source changed during rolling transfer: %w", err)
			}
			if err := emit(rollingOp{Offset: offset, Data: buffer[:n]}); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			offset += int64(n)
		}
		return nil
	}
	w := rollingWindow{reader: bufio.NewReaderSize(bounded, blockSize), data: make([]byte, blockSize), unread: size}
	if err := w.fill(); err != nil {
		return err
	}
	literal := make([]byte, 0, blockSize)
	var literalOffset int64
	var hashInterval int64 = -1
	var strongChecks int
	flush := func() error {
		if len(literal) == 0 {
			return nil
		}
		if err := emit(rollingOp{Offset: literalOffset, Data: literal}); err != nil {
			return err
		}
		literal = literal[:0]
		return nil
	}
	for offset := int64(0); offset < size; {
		if err := ctx.Err(); err != nil {
			return err
		}
		var matched *rollingBlock
		skip := 1
		interval := offset / int64(blockSize)
		if interval != hashInterval {
			hashInterval, strongChecks = interval, 0
		}
		if w.length == blockSize {
			if _, candidate := weak[w.weak]; candidate {
				if strongChecks >= maxRollingStrongChecks {
					skip = blockSize - int(offset%int64(blockSize))
				} else {
					strongChecks++
					hash := w.hash(blockSize)
					matched = full[strongKey{w.weak, hash}]
					if same := aligned[offset]; matched != nil && same != nil && same.Weak == w.weak && same.Hash == hash {
						matched = same
					}
				}
			}
		}
		if matched == nil {
			for _, block := range short[offset] {
				if block.Length > int64(w.length) {
					continue
				}
				n := int(block.Length)
				if w.checksum(n) == block.Weak {
					if w.hash(n) == block.Hash {
						matched = block
						break
					} else {
						skip = max(skip, n)
					}
				}
			}
		}
		if matched != nil {
			if err := flush(); err != nil {
				return err
			}
			if err := emit(rollingOp{Offset: offset, Block: matched}); err != nil {
				return err
			}
			skip = int(matched.Length)
		} else {
			for copied := 0; copied < skip; {
				if len(literal) == 0 {
					literalOffset = offset + int64(copied)
				}
				start := (w.head + copied) % blockSize
				n := min(skip-copied, blockSize-start, blockSize-len(literal))
				literal = append(literal, w.data[start:start+n]...)
				copied += n
				if len(literal) == blockSize {
					if err := flush(); err != nil {
						return err
					}
				}
			}
		}
		offset += int64(skip)
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := w.consume(skip); err != nil {
			return err
		}
	}
	if err := flush(); err != nil {
		return err
	}
	return ctx.Err()
}
