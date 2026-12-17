package downloads

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net"
	"slices"
	"sort"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/statefile"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/peer"
)

const offlineAfter = 5 * time.Second

type link struct {
	device dm.Peer // guarded by Manager.mu
	client pb.DownloadServiceClient
	cancel context.CancelFunc
}
type report struct {
	progress dm.Progress
	direct   *link
	seen     time.Time
	sequence int64
}

func (m *Manager) peers() []dm.Peer {
	m.mu.Lock()
	defer m.mu.Unlock()
	recent := map[string]dm.Peer{}
	for _, l := range m.links {
		p := l.device
		if p.ID != "" && p.LastSeen.After(recent[p.ID].LastSeen) {
			p.Online = time.Since(p.LastSeen) < offlineAfter
			recent[p.ID] = p
		}
	}
	peers := make([]dm.Peer, 0, len(recent))
	for _, p := range recent {
		peers = append(peers, p)
	}
	sort.Slice(peers, func(i, j int) bool {
		if peers[i].Name == peers[j].Name {
			return peers[i].ID < peers[j].ID
		}
		return peers[i].Name < peers[j].Name
	})
	return peers
}

func (m *Manager) discover() {
	defer m.network.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		addresses := m.cfg.Addresses()
		// Automatic endpoints are leases. Reclaim slots when a laptop
		// roams, or a peer comes back on a different port.
		if m.cfg.LAN != nil {
			m.mu.Lock()
			for addr, l := range m.links {
				if !slices.Contains(addresses, addr) {
					l.cancel()
					delete(m.links, addr)
				}
			}
			m.mu.Unlock()
		}
		for _, addr := range addresses {
			m.connect(addr)
		}
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (m *Manager) connect(addr string) {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.links[addr] != nil || len(m.links) >= maxMembers*2 || m.cfg.Dial == nil {
		return
	}
	conn, err := grpc.NewClient(addr, m.cfg.Dial...)
	if err != nil {
		return
	}
	ctx, cancel := context.WithCancel(m.ctx)
	l := &link{client: pb.NewDownloadServiceClient(conn), cancel: cancel}
	m.links[addr] = l
	m.network.Add(1)
	go func() {
		defer m.network.Done()
		defer conn.Close()
		defer cancel()
		delay := time.Duration(0)
		var observed string
		var refresh time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
			if err := m.poll(ctx, l); err != nil {
				delay = 2 * time.Second
				observed = ""
			} else {
				delay = 350 * time.Millisecond
				if m.cfg.SessionPeer != nil {
					m.mu.Lock()
					id := l.device.ID
					m.mu.Unlock()
					if id != observed || time.Now().After(refresh) {
						observed = id
						refresh = time.Now().Add(30 * time.Second)
						m.network.Go(func() { m.checkSession(conn, addr, id) })
					}
				}
			}
		}
	}()
}

// Reuse the authenticated connection for a single capability query. Folder
// support is optional. A slow or older endpoint must not stall List or chunks.
func (m *Manager) checkSession(conn *grpc.ClientConn, address, id string) {
	ctx, cancel := context.WithTimeout(m.ctx, 2*time.Second)
	defer cancel()
	var remote peer.Peer
	device, err := pb.NewTransferSessionServiceClient(conn).Device(ctx, &pb.Empty{}, grpc.Peer(&remote))
	if err == nil && ctx.Err() == nil && authenticated(ctx, &remote, id) {
		m.cfg.SessionPeer(address, device)
	}
}

func (m *Manager) poll(parent context.Context, l *link) error {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	start := time.Now()
	stream, err := l.client.List(ctx, m.subscriptions())
	if err != nil {
		return err
	}
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	id, err := remoteID(stream.Context())
	if err != nil {
		return err
	}
	h := first.Device
	if id == m.cfg.Device.ID || !validHello(h) {
		return errInvalidReport
	}
	if err := m.observeService(id, h); err != nil {
		return err
	}
	m.mu.Lock()
	l.device = dm.Peer{Role: h.Role, Handoff: h.HandoffVersion >= 1, ID: id, Name: h.Name, Destinations: h.DestinationsVersion >= 1, Online: true, Mode: h.ReceiveMode, LastSeen: time.Now(), Latency: time.Since(start)}
	m.mu.Unlock()
	for n := 0; n <= maxJobs; n++ {
		offer, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if n == maxJobs || !validID(offer.Job) || offer.Generation == 0 || len(offer.Progress) < 1 || len(offer.Progress) > maxMembers || offer.Progress[0].GetId() != id {
			return errInvalidReport
		}
		if err := m.process(ctx, l, offer); err != nil && ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return nil
}

func (m *Manager) process(ctx context.Context, l *link, offer *pb.DownloadListing) error {
	m.mu.Lock()
	j, ignore := m.jobs[offer.Job], m.ignoreOffer(offer.Job)
	m.mu.Unlock()
	if m.cfg.Lifetime.Temporary() {
		// Keep reports for our own active uploads, but never even request
		// a descriptor for another device's job.
		if j == nil {
			return nil
		}
		j.mu.Lock()
		history := j.history
		j.mu.Unlock()
		if history {
			return nil
		}
	}
	if ignore || j == nil && m.current().Mode == "off" {
		return nil
	}
	if j == nil || j.needsHeader(offer) {
		ref := &pb.DownloadRef{Job: offer.Job, Generation: offer.Generation}
		desc, err := l.client.Describe(ctx, ref)
		if err != nil {
			return err
		}
		h, err := decodeManifest(offer.Job, desc.Manifest, desc.Signature)
		if err != nil {
			return err
		}
		if !m.cfg.LAN.VerifyOrigin(h.LAN, h.Origin, h.Key) || !h.eligible(m.cfg.Device.ID) || !h.eligible(offer.Progress[0].Id) || h.Origin == m.cfg.Device.ID || h.Generation != offer.Generation {
			return errInvalidReport
		}
		if j == nil {
			j, err = m.admit(h, desc.Signature, offer)
			if err != nil {
				return err
			}
		}
		j.updateHeader(h, desc.Signature)
	}
	j.note(l, offer)
	return nil
}

// Caller holds m.mu. A saved job in this profile still owns its original
// progress, explicit resume, sharing and delivery confirmations.
func (m *Manager) ignoreOffer(id string) bool {
	return m.forgotten[id] || m.jobs[id] == nil && m.cfg.PriorJobs[id]
}

func (m *Manager) admit(h manifest, sig []byte, offer *pb.DownloadListing) (*job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := fingerprint(h.Key)
	if existing := m.jobs[id]; existing != nil {
		return existing, nil
	}
	if m.closed || m.ignoreOffer(id) || len(m.jobs) >= maxJobs {
		return nil, errors.New("cannot accept another download")
	}
	p := m.current()
	if p.Mode == "off" {
		return nil, errors.New("receiving is off")
	}
	state := dm.Queued
	if p.Mode == "manual" {
		state = dm.Offered
	}
	rec := record{Assigned: p.Inbox, Header: h, Signature: sig, Folder: p.Inbox.Folder, State: state, Created: time.Now()}
	if m.openLAN() && offer.GetArchive() {
		rec.Archive = true
		// Retain the authenticated supplier so progress can return.
		if len(offer.Progress) > 0 {
			rec.OpenPeers = []string{offer.Progress[0].Id}
		}
	} else {
		rec.CatchUp = m.catchUpSet(h)
	}
	if err := m.resolveReservation(&rec); err != nil {
		return nil, err
	}
	j := m.newJob(rec)
	if err := statefile.Write(j.recordPath(), j.rec); err != nil {
		return nil, err
	}
	m.jobs[j.id] = j
	m.consumeReservation(j.id)
	j.start()
	return j, nil
}

func (j *job) needsHeader(offer *pb.DownloadListing) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	r := j.rec
	if j.next != nil {
		r.Header, r.Signature = j.next.header, j.next.signature
	}
	if len(r.Key) > 0 || r.State == dm.Canceled || r.State == dm.Complete || offer.Generation < r.Header.Generation {
		return false
	}
	if offer.Generation == r.Header.Generation && len(r.Header.Digest) > 0 {
		return false
	}
	rev := sha256.Sum256(r.Signature)
	return !bytes.Equal(rev[:], offer.Revision)
}

func (j *job) updateHeader(h manifest, sig []byte) {
	j.mu.Lock()
	defer j.mu.Unlock()
	old := j.rec.Header
	if j.next != nil {
		old = j.next.header
	}
	if len(j.rec.Key) > 0 || h.Origin != old.Origin || h.Generation < old.Generation ||
		!bytes.Equal(old.Key, h.Key) || old.Kind != h.Kind || !slices.Equal(old.Targets, h.Targets) {
		return
	}
	if h.Generation == old.Generation {
		// For a given generation the only permitted transitions are
		// unknown -> known length and adding the final digest.
		if old.Name != h.Name || !slices.Equal(old.Files, h.Files) ||
			len(old.Digest) > 0 || h.Total < 0 || (old.Total >= 0 && (old.Total != h.Total || len(h.Digest) == 0)) {
			return
		}
	}
	j.next = &signedHeader{h, sig}
}

func (j *job) note(l *link, offer *pb.DownloadListing) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.rec.State == dm.Canceled {
		return
	}
	h := j.rec.Header
	if j.next != nil {
		h = j.next.header
	}
	if offer.Generation != h.Generation {
		return
	}
	now := time.Now()
	for i, p := range offer.Progress {
		if p == nil || !validID(p.Id) || p.Id == j.host.cfg.Device.ID || !h.eligible(p.Id) || len(p.Name) > 512 || len(p.State) > 32 || len(p.Verified) > int(maxBytes/dm.ChunkSize/8) || len(p.Receiving) > int(maxBytes/dm.ChunkSize/8) || p.VerifiedBytes < 0 || p.VerifiedBytes > maxBytes {
			continue
		}
		old, known := j.remote[p.Id]
		if !known && len(j.remote) >= maxMembers {
			continue
		}
		if p.Parent != "" && !validID(p.Parent) || p.UpdatedMs <= 0 || p.Rate < 0 || h.Total >= 0 && p.VerifiedBytes > h.Total {
			continue
		}
		switch p.State {
		case dm.Queued, dm.Running, dm.Waiting, dm.Verifying, dm.Paused, dm.Failed, dm.NeedsFolder, dm.Moving:
		case dm.Offered, dm.Canceled:
			if p.VerifiedBytes != 0 || len(p.Verified) != 0 || len(p.Receiving) != 0 {
				continue
			}
		case dm.Complete:
			if p.VerifiedBytes != h.Total {
				continue
			}
		default:
			continue
		}
		// Compare the reporter clock only against earlier values from the
		// same device. Local freshness uses monotonic arrival time, so a
		// relay cannot refresh a stale report by echoing it back.
		var direct *link
		if i == 0 {
			direct = l
		} else if p.UpdatedMs <= old.sequence || old.direct != nil && now.Sub(old.seen) < offlineAfter {
			continue
		}
		progress := dm.Progress{Peer: dm.Peer{ID: p.Id, Name: p.Name, LastSeen: now, Online: true}, Parent: p.Parent, State: p.State, Bytes: p.VerifiedBytes, Verified: p.Verified, Receiving: p.Receiving, Rate: p.Rate}
		if i == 0 {
			progress.Role = l.device.Role
			progress.Handoff = l.device.Handoff
		}
		if i == 0 && h.Origin == j.host.cfg.Device.ID && len(p.DestinationLabel) <= 160 {
			progress.Destination = p.DestinationLabel
		}
		if old.direct != direct || now.Sub(old.seen) >= offlineAfter || progress.State != dm.Complete || !progress.Handoff {
			delete(j.confirmations, p.Id)
		}
		j.remote[p.Id] = report{progress: progress, direct: direct, seen: now, sequence: p.UpdatedMs}
	}
	select {
	case j.wake <- struct{}{}:
	default:
	}
}
