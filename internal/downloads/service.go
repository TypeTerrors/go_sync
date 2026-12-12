package downloads

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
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

// The service belongs to the TLS trust group. A claimed mDNS identity or a
// record in the local peer table is never sufficient to read any job.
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
	return &pb.DownloadHello{Name: m.cfg.Device.Name, Port: uint32(m.cfg.Port), DestinationsVersion: 1, ReceiveMode: m.current().Mode}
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
	// Dial back only the authenticated caller's network address. This lets
	// progress travel upstream even if only one side discovered the other.
	p, _ := peer.FromContext(ctx)
	if host, _, err := net.SplitHostPort(p.Addr.String()); err == nil && net.ParseIP(host) != nil {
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
		offer := j.listing(id, direct)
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

func (j *job) listing(id string, direct map[string]bool) *pb.DownloadListing {
	j.mu.Lock()
	defer j.mu.Unlock()
	h := j.rec.Header
	if j.rec.Private || !h.eligible(id) || len(j.rec.Signature) == 0 {
		return nil
	}
	// Report an unaccepted or canceled copy only to devices already
	// participating in the job. This is a status update, never a new offer.
	if j.rec.State == dm.Offered || j.rec.State == dm.Canceled {
		if _, known := j.remote[id]; !known {
			return nil
		}
	}
	rev := sha256.Sum256(j.rec.Signature)
	result := &pb.DownloadListing{Job: j.id, Generation: h.Generation, Revision: rev[:], Progress: []*pb.DownloadProgress{progressMessage(j.localLocked())}}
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
		if !r.Private && r.Header.eligible(id) && r.Header.Generation == ref.Generation && len(r.Signature) > 0 && r.State != dm.Canceled && r.State != dm.Offered {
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
	return h != nil && len(h.Direct) <= maxMembers && h.Port > 0 && h.Port <= 65535 && len(h.Name) > 0 && len(h.Name) <= 512 && (h.ReceiveMode == "automatic" || h.ReceiveMode == "off" || h.ReceiveMode == "manual")
}

var errInvalidReport = errors.New("invalid device report")
