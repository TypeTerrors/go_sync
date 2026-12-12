package downloads

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/servers"
	"github.com/TypeTerrors/go_sync/internal/statefile"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
	"golang.org/x/text/unicode/norm"
)

// Use a torrent storage adapter so the peer library writes directly to the
// GoSync stage. No second full-size copy, and no unverified range can be
// announced. The client creates this layout once it has checked metadata.
type swarmStorage struct {
	job               *job
	pieces            []swarmPiece
	err               chan error
	ready             chan struct{}
	mu                sync.Mutex
	pending           map[int]bool
	head, prioritized int
}

func (s *swarmStorage) fail(err error) {
	select {
	case s.err <- err:
	default:
	}
}

func (s *swarmStorage) OpenTorrent(_ context.Context, info *metainfo.Info, _ metainfo.Hash) (impl storage.TorrentImpl, err error) {
	defer func() {
		if err != nil {
			s.fail(err)
		}
	}()
	if info.PieceLength <= 0 || info.PieceLength > 256<<20 || info.NumPieces() > 4<<20 {
		return impl, errors.New("invalid torrent piece layout")
	}
	h := s.job.rec.Header
	h.Name = norm.NFC.String(info.BestName())
	h.Total = 0
	h.Files = nil
	h.Digest = nil
	var lengths []int64
	for f := range info.UpvertedFilesIter() {
		if f.Length < 0 || f.Length > maxBytes-h.Total || len(h.Files) >= maxFiles {
			return impl, errors.New("torrent exceeds download limits")
		}
		h.Total += f.Length
		if info.IsDir() {
			parts := f.BestPath()
			for _, part := range parts {
				if err = servers.PortableName(norm.NFC.String(part)); err != nil {
					return impl, err
				}
			}
			h.Files = append(h.Files, dm.File{Name: norm.NFC.String(strings.Join(parts, "/")), Size: f.Length})
		}
		if info.HasV2() {
			lengths = append(lengths, f.Length)
		}
	}
	if !info.HasV2() {
		lengths = []int64{h.Total}
	}
	var pieces int64
	for _, length := range lengths {
		pieces += (length + info.PieceLength - 1) / info.PieceLength
	}
	if pieces != int64(info.NumPieces()) || pieces > 4<<20 {
		return impl, errors.New("torrent length disagrees with piece count")
	}
	resume := len(s.job.rec.Signature) > 0
	if err = s.job.prepare(h, nil, ""); err != nil {
		return impl, err
	}
	// V2 files are piece aligned in the swarm. The mirror transports only
	// the actual file bytes, so skip inter-file padding here.
	s.pieces = make([]swarmPiece, int(pieces))
	var offset int64
	i := 0
	for _, length := range lengths {
		for length > 0 {
			n := min(length, info.PieceLength)
			p := &s.pieces[i]
			p.store, p.offset, p.length = s, offset, n
			if !resume {
				p.state.Store(-1)
			}
			length -= n
			offset += n
			i++
		}
	}
	return storage.TorrentImpl{
		Piece: func(p metainfo.Piece) storage.PieceImpl { return &s.pieces[p.Index()] },
		Close: func() error { return nil },
	}, nil
}

type swarmPiece struct {
	store          *swarmStorage
	offset, length int64
	// 0 asks the library to recheck disk on resume, -1 is missing, 1 verified.
	state atomic.Int32
}

func (p *swarmPiece) ReadAt(data []byte, off int64) (int, error) {
	if off < 0 || off >= p.length {
		return 0, io.EOF
	}
	n := min(int64(len(data)), p.length-off)
	if err := p.store.job.payload.readAt(data[:n], p.offset+off); err != nil {
		return 0, err
	}
	if n != int64(len(data)) {
		return int(n), io.EOF
	}
	return len(data), nil
}

func (p *swarmPiece) WriteAt(data []byte, off int64) (int, error) {
	if off < 0 || off > p.length-int64(len(data)) {
		return 0, io.ErrShortWrite
	}
	if err := p.store.job.payload.writeAt(data, p.offset+off, false); err != nil {
		p.store.fail(err)
		return 0, err
	}
	// Swarm blocks are much smaller than a GoSync chunk. Record every
	// touched interval while waiting for the enclosing pieces to verify.
	j := p.store.job
	j.rate.add(len(data))
	j.mu.Lock()
	for k := (p.offset + off) / dm.ChunkSize; k <= (p.offset+off+int64(len(data))-1)/dm.ChunkSize; k++ {
		if !j.local.Verified.Has(int(k)) {
			j.local.Receiving.Set(int(k))
		}
	}
	j.mu.Unlock()
	return len(data), nil
}
func (p *swarmPiece) Completion() storage.Completion {
	state := p.state.Load()
	return storage.Completion{Ok: state != 0, Complete: state == 1}
}
func (p *swarmPiece) MarkNotComplete() error { p.state.Store(-1); return nil }
func (p *swarmPiece) MarkComplete() error {
	p.state.Store(1)
	s := p.store
	s.mu.Lock()
	for k := p.offset / dm.ChunkSize; k <= (p.offset+p.length-1)/dm.ChunkSize; k++ {
		s.pending[int(k)] = true
	}
	s.mu.Unlock()
	select {
	case s.ready <- struct{}{}:
	default:
	}
	return nil
}

// Prioritize a small moving window to complete whole GoSync chunks early.
// The rest of the torrent stays requestable, including when a piece in
// this window has no available holder.
func (s *swarmStorage) prioritize(t *torrent.Torrent) {
	for s.head < len(s.pieces) && s.pieces[s.head].Completion().Complete {
		s.head++
	}
	if s.head == len(s.pieces) {
		return
	}
	limit := s.pieces[s.head].offset + 4*dm.ChunkSize
	s.prioritized = max(s.head, s.prioritized)
	for s.prioritized < min(len(s.pieces), s.head+128) && s.pieces[s.prioritized].offset < limit {
		t.Piece(s.prioritized).SetPriority(torrent.PiecePriorityHigh)
		s.prioritized++
	}
}

func (s *swarmStorage) flush(ctx context.Context, buf []byte) error {
	s.mu.Lock()
	pending := s.pending
	s.pending = make(map[int]bool)
	s.mu.Unlock()
	j := s.job
	for index := range pending {
		if err := ctx.Err(); err != nil {
			return err
		}
		if j.local.Verified.Has(index) {
			continue
		}
		offset := int64(index) * dm.ChunkSize
		n := j.rec.Header.chunkLength(index)
		end := offset + int64(n)
		i := sort.Search(len(s.pieces), func(i int) bool { return s.pieces[i].offset+s.pieces[i].length > offset })
		complete := true
		for ; i < len(s.pieces) && s.pieces[i].offset < end; i++ {
			if !s.pieces[i].Completion().Complete {
				complete = false
				break
			}
		}
		if !complete {
			continue
		}
		if err := j.payload.readAt(buf[:n], offset); err != nil {
			return err
		}
		if err := j.seal(index, buf[:n], nil, true); err != nil {
			return err
		}
	}
	return nil
}

func (j *job) infoPath() string { return filepath.Join(j.host.cfg.StateDir, j.id+".info") }

// Cache just the info dictionary. A re-open can check completed pieces
// before more peers arrive. A damaged cache falls back to normal discovery.
func (j *job) useCachedInfo(spec *torrent.TorrentSpec) {
	data, err := os.ReadFile(j.infoPath())
	if err != nil || len(data) == 0 {
		return
	}
	if spec.InfoHash != (metainfo.Hash{}) && metainfo.HashBytes(data) != spec.InfoHash {
		return
	}
	if spec.InfoHashV2.Ok && sha256.Sum256(data) != spec.InfoHashV2.Value {
		return
	}
	spec.InfoBytes = data
}

func (j *job) magnet(ctx context.Context) error {
	store := &swarmStorage{job: j, err: make(chan error, 1), ready: make(chan struct{}, 1), pending: make(map[int]bool)}
	cfg := torrent.NewDefaultClientConfig()
	cfg.ListenPort = 0
	cfg.NoDefaultPortForwarding = true
	cfg.DefaultStorage = store
	cfg.Slogger = slog.New(slog.DiscardHandler)
	cfg.NoUpload = true
	cfg.DisableWebtorrent = true
	cfg.NoDHT = j.host.cfg.NoDHT
	spec, err := torrent.TorrentSpecFromMagnetUri(j.rec.Source)
	if err != nil {
		return errors.New("could not parse magnet")
	}
	j.useCachedInfo(spec)
	j.mu.Lock()
	j.rec.State = dm.Waiting
	j.mu.Unlock()
	cl, err := torrent.NewClient(cfg)
	if err != nil {
		return err
	}
	defer cl.Close()
	// Allow metadata exchange first. Explicitly enabling payload requests
	// after setting priorities also wakes peers already connected at GotInfo.
	spec.DisallowDataDownload = true
	t, _, err := cl.AddTorrentSpec(spec)
	if err != nil {
		return fmt.Errorf("open magnet: %w", err)
	}
	t.SetOnWriteChunkError(store.fail)
	deadline := time.NewTimer(3 * time.Minute)
	defer deadline.Stop()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	gotInfo := t.GotInfo()
	var lastChange time.Time
	var received int64
	var reconnect *torrent.PeerInfo
	reconnectDelay := 5 * time.Second
	buf := make([]byte, dm.ChunkSize)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return errors.New("metadata unavailable, retry when peers are online")
		case err := <-store.err:
			return err
		case <-t.Closed():
			return errors.New("torrent closed")
		case <-gotInfo:
			gotInfo = nil
			deadline.Stop()
			if len(spec.InfoBytes) == 0 {
				if err := statefile.WriteBytes(j.infoPath(), t.Metainfo().InfoBytes); err != nil {
					return err
				}
			}
			t.DownloadAll()
			store.prioritize(t)
			t.AllowDataDownload()
			lastChange = time.Now()
			if j.rec.Header.Total == 0 {
				return nil
			}
		case <-store.ready:
			if err = store.flush(ctx, buf); err != nil {
				return err
			}
			if gotInfo == nil {
				store.prioritize(t)
			}
		case <-ticker.C:
			stats := t.Stats()
			// A lone seeder can finish the metadata handshake and leave the
			// request queue idle. Reconnect that outgoing connection with
			// the metadata in hand. Never cycle a healthy swarm.
			if gotInfo == nil {
				if reconnect != nil && stats.ActivePeers == 0 {
					// The library ignores a dial while the previous
					// connection is still being removed asynchronously.
					t.AddPeers([]torrent.PeerInfo{*reconnect})
					reconnect = nil
				}
				if n := t.BytesCompleted(); n != received {
					received, lastChange = n, time.Now()
				} else if stats.ActivePeers == 1 && stats.ConnectedSeeders == 1 && time.Since(lastChange) > reconnectDelay {
					for _, peer := range t.PeerConns() {
						if peer.Discovery == torrent.PeerSourceIncoming {
							continue
						}
						addr := torrent.PeerInfo{Addr: peer.RemoteAddr, Source: peer.Discovery, Trusted: peer.Discovery == torrent.PeerSourceDirect}
						_ = peer.Close()
						reconnect = &addr
						break
					}
					reconnectDelay = min(2*reconnectDelay, 2*time.Minute)
					lastChange = time.Now()
				}
			}
			j.mu.Lock()
			j.swarmPeers = stats.ActivePeers
			j.swarmBytes = received
			j.mu.Unlock()
		}
		if gotInfo == nil && j.local.Bytes == j.rec.Header.Total {
			return nil
		}
	}
}
