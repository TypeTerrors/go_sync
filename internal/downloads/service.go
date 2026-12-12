package downloads

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"strconv"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

type service struct {
	pb.UnimplementedDownloadServiceServer
	host *Manager
}

func (m *Manager) Register(server grpc.ServiceRegistrar) {
	pb.RegisterDownloadServiceServer(server, &service{host: m})
}

// Both the invitation and automatic transports verify the TLS client and
// server. An mDNS name alone never establishes the caller's identity.
func remoteID(ctx context.Context) (string, error) {
	p, ok := peer.FromContext(ctx)
	if ok {
		if auth, ok := p.AuthInfo.(credentials.TLSInfo); ok && len(auth.State.VerifiedChains) > 0 && len(auth.State.PeerCertificates) > 0 {
			return fingerprint(auth.State.PeerCertificates[0].Raw), nil
		}
	}
	return "", status.Error(codes.Unauthenticated, "download service requires mutual TLS")
}

func (m *Manager) hello() *pb.DownloadHello {
	h := &pb.DownloadHello{Role: m.cfg.Lifetime.Role(), Name: m.cfg.Device.Name, Port: uint32(m.cfg.Port), DestinationsVersion: 1, ReceiveMode: m.current().Mode}
	if !m.cfg.Lifetime.Temporary() && m.cfg.Signer != nil {
		h.HandoffVersion = 1
	}
	return h
}

func (m *Manager) subscriptions() *pb.DownloadHello {
	h := m.hello()
	for _, p := range m.peers() {
		if p.Online && len(h.Direct) < maxMembers {
			h.Direct = append(h.Direct, p.ID)
		}
	}
	return h
}

func (s *service) List(hello *pb.DownloadHello, stream pb.DownloadService_ListServer) error {
	ctx := stream.Context()
	id, err := remoteID(ctx)
	if err != nil {
		return err
	}
	if id == s.host.cfg.Device.ID || !validHello(hello) {
		return status.Error(codes.InvalidArgument, "invalid device")
	}
	if err := s.host.observeService(id, hello); err != nil {
		return status.Error(codes.Unavailable, "unable to save service membership")
	}
	// Dial back only the authenticated caller's network address. This lets
	// progress travel upstream even if only one side discovered the other.
	p, _ := peer.FromContext(ctx)
	if host, _, err := net.SplitHostPort(p.Addr.String()); s.host.cfg.LAN == nil && err == nil && net.ParseIP(host) != nil {
		s.host.connect(net.JoinHostPort(host, strconv.Itoa(int(hello.Port))))
	}
	if err := stream.Send(&pb.DownloadListing{Device: s.host.hello()}); err != nil {
		return err
	}
	direct := map[string]bool{id: true}
	for _, peerID := range hello.Direct {
		direct[peerID] = true
	}
	for _, j := range s.host.list() {
		offer := j.listing(id, direct, hello)
		if offer != nil {
			if err := stream.Send(offer); err != nil {
				return err
			}
		}
	}
	return nil
}

func progressMessage(p dm.Progress) *pb.DownloadProgress {
	return &pb.DownloadProgress{Id: p.ID, Name: p.Name, Parent: p.Parent, State: p.State, VerifiedBytes: p.Bytes,
		Verified: p.Verified, Receiving: p.Receiving, Rate: p.Rate, UpdatedMs: p.LastSeen.UnixMilli()}
}

func (j *job) listing(id string, direct map[string]bool, hello *pb.DownloadHello) *pb.DownloadListing {
	j.mu.Lock()
	defer j.mu.Unlock()
	h := j.rec.Header
	if hello.GetRole() == peerprofile.Interactive && h.Origin != id {
		return nil
	}
	if j.history || j.issue != "" || j.rec.Private || !j.host.sameNetwork(h) || !h.eligible(id) || len(j.rec.Signature) == 0 {
		return nil
	}
	// Report an unaccepted or canceled copy only to devices already
	// participating in the job. This is a status update, never a new offer.
	if j.rec.State == dm.Offered || j.rec.State == dm.Canceled {
		if _, known := j.remote[id]; !known {
			return nil
		}
	}
	archived := j.host.openLAN() && !j.rec.live() && time.Now().After(j.offerUntil)
	if !j.allowListing(id, hello, archived) {
		return nil
	}
	if !j.rec.Shared && len(j.rec.Key) > 0 && hello.GetReceiveMode() != "off" {
		j.rec.Shared = true
		if err := j.saveLocked(); err != nil {
			j.rec.Shared = false
			return nil
		}
	}
	rev := sha256.Sum256(j.rec.Signature)
	result := &pb.DownloadListing{Archive: archived, Job: j.id, Generation: h.Generation, Revision: rev[:], Progress: []*pb.DownloadProgress{progressMessage(j.localLocked())}}
	if id == h.Origin {
		result.Progress[0].DestinationLabel = j.publicLabel()
	}
	// Forward reports with their original timestamps. A relay that loses
	// contact with a child must not keep that child appearing live forever.
	size := 0
	for _, r := range j.remote {
		p := r.progress
		if direct[p.ID] || !h.eligible(p.ID) || time.Since(r.seen) > offlineAfter {
			continue
		}
		size += len(p.Verified) + len(p.Receiving)
		if len(result.Progress) >= maxMembers || size > 2<<20 {
			break
		}
		msg := progressMessage(p)
		msg.UpdatedMs = r.sequence
		result.Progress = append(result.Progress, msg)
	}
	return result
}

func (m *Manager) sameNetwork(h manifest) bool {
	if m.cfg.LAN == nil {
		return h.LAN == nil
	}
	return h.LAN != nil && h.LAN.Mode == m.cfg.LAN.Mode()
}

func (r record) participant(id string) bool {
	h := r.Header
	return h.LAN == nil || h.LAN.Mode != "open" || id == h.Origin || slices.Contains(h.Targets, id) || slices.Contains(r.OpenPeers, id)
}

// In open mode a newcomer may join a live job but must not receive the
// archive from a different LAN. Allow brief discovery time for small files.
// Remember actual subscribers so a returning device can finish after restart.
// Caller holds j.mu. Describe and ReadChunk require the same admission.
func (r record) live() bool {
	return !r.Archive && (r.State == dm.Running || r.State == dm.Verifying || r.State == dm.Waiting || time.Since(r.Created) <= 15*time.Second)
}

func (j *job) allowListing(id string, hello *pb.DownloadHello, archived bool) bool {
	r := &j.rec
	if r.participant(id) {
		return true
	}
	if len(r.OpenPeers) >= maxMembers || hello.GetReceiveMode() == "off" || archived && (hello.GetRole() != peerprofile.Service || !j.canCatchUp(id)) {
		return false
	}
	r.OpenPeers = append(r.OpenPeers, id)
	if err := j.saveLocked(); err != nil {
		r.OpenPeers = r.OpenPeers[:len(r.OpenPeers)-1]
		return false
	}
	return true
}

func (s *service) access(ctx context.Context, ref *pb.DownloadRef) (record, *payload, error) {
	id, err := remoteID(ctx)
	if err != nil {
		return record{}, nil, err
	}
	j := s.host.lookup(ref.Job)
	if j != nil {
		j.mu.Lock()
		defer j.mu.Unlock()
		r := j.rec
		if !j.history && j.issue == "" && !r.Private && s.host.sameNetwork(r.Header) && r.participant(id) && r.Header.eligible(id) && r.Header.Generation == ref.Generation && len(r.Signature) > 0 && r.State != dm.Canceled && r.State != dm.Offered {
			if r.State == dm.Paused || r.State == dm.Failed || !j.local.Verified.Has(int(ref.Index)) {
				return r, nil, nil
			}
			return r, j.payload, nil
		}
	}
	return record{}, nil, status.Error(codes.NotFound, "unavailable download")
}

func (s *service) Describe(ctx context.Context, ref *pb.DownloadRef) (*pb.DownloadDescriptor, error) {
	r, _, err := s.access(ctx, ref)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(r.Header)
	if err != nil {
		return nil, err
	}
	return &pb.DownloadDescriptor{Manifest: data, Signature: r.Signature}, nil
}

func (s *service) ReadChunk(ctx context.Context, ref *pb.DownloadRef) (*pb.DownloadChunk, error) {
	r, p, err := s.access(ctx, ref)
	if err != nil {
		return nil, err
	}
	index := int(ref.Index)
	n := r.Header.chunkLength(index)
	if p == nil || n == 0 {
		return nil, status.Error(codes.Unavailable, "chunk is not ready")
	}
	release, err := s.host.cfg.Budget.AcquireUpload(ctx, int64(n))
	if err != nil {
		return nil, err
	}
	defer release()
	data := make([]byte, n)
	signature, err := p.checked(r.Header, index, data)
	if err != nil {
		return nil, status.Error(codes.DataLoss, "chunk is missing or changed")
	}
	s.host.upload.add(n)
	return &pb.DownloadChunk{Data: data, Signature: signature}, nil
}

func validHello(h *pb.DownloadHello) bool {
	if h == nil || h.Role != "" && h.Role != peerprofile.Service && h.Role != peerprofile.Interactive || h.Role == peerprofile.Interactive && h.ReceiveMode != "off" {
		return false
	}
	return len(h.Direct) <= maxMembers && h.Port > 0 && h.Port <= 65535 && len(h.Name) > 0 && len(h.Name) <= 512 && (h.ReceiveMode == "automatic" || h.ReceiveMode == "off" || h.ReceiveMode == "manual")
}

var errInvalidReport = errors.New("invalid device report")
