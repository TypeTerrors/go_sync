package sessions

import (
	"context"
	"crypto/subtle"
	"net"
	"strconv"
	"time"

	"github.com/TypeTerrors/go_sync/internal/servers"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

type peerService struct {
	pb.UnimplementedTransferSessionServiceServer
	manager *Manager
}

func (m *Manager) deviceMessage() *pb.SessionDevice {
	m.mu.Lock()
	defer m.mu.Unlock()
	receiving, publicError := m.receivingLocked()
	return &pb.SessionDevice{Id: m.device.ID, Name: m.device.Name, Protocol: Protocol, Port: uint32(m.cfg.Port), ReceiveMode: receiving.Mode, ReceiveFolder: m.receiveLabel(), ReceiveError: publicError}
}
func (s *peerService) Device(context.Context, *pb.Empty) (*pb.SessionDevice, error) {
	return s.manager.deviceMessage(), nil
}
func tokenEqual(a, b string) bool {
	return len(a) == 64 && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
func (s *peerService) Offer(ctx context.Context, offer *pb.SessionOffer) (*pb.SessionReply, error) {
	if offer == nil || !validHex(offer.Id, 16) || !validHex(offer.Capability, 32) || !validLabel(offer.Label) || offer.Source == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid transfer session offer")
	}
	if offer.SourceFolderLabel != "" && !validLabel(offer.SourceFolderLabel) {
		return nil, status.Error(codes.InvalidArgument, "invalid source folder label")
	}
	m := s.manager
	if offer.Source.Id == m.device.ID {
		return nil, status.Error(codes.InvalidArgument, "cannot offer to this device itself")
	}
	remote, ok := peer.FromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unavailable, "missing transport peer")
	}
	host, _, err := net.SplitHostPort(remote.Addr.String())
	if err != nil || net.ParseIP(host) == nil {
		return nil, status.Error(codes.InvalidArgument, "offer requires an IP transport peer")
	}
	// Receiving an offer must not erase this sender's reverse-direction
	// policy or inbox label from the folder picker.
	source, err := folderPeer(net.JoinHostPort(host, strconv.Itoa(int(offer.Source.Port))), offer.Source)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid source device")
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, status.Error(codes.Unavailable, "GoSync is stopping")
	}
	if m.cfg.SuspendReceivers {
		m.mu.Unlock()
		return nil, status.Error(codes.PermissionDenied, "interactive peer does not receive folder transfers")
	}
	if r := m.jobs[offer.Id]; r != nil {
		if r.saved.Session.Role != "receive" || r.saved.Session.Source.ID != source.ID || !tokenEqual(r.saved.Capability, offer.Capability) {
			m.mu.Unlock()
			return nil, status.Error(codes.PermissionDenied, "session identity collision")
		}
		if r.saved.Session.Source.Address != source.Address {
			r.saved.Session.Source = source
			if err = m.persistLocked(r); err != nil {
				m.mu.Unlock()
				return nil, err
			}
		}
		if m.cfg.ReceiveMode == "off" && r.saved.Session.Folder == "" && !terminal(r.saved.Session.State) {
			m.mu.Unlock()
			return nil, status.Error(codes.PermissionDenied, "receiving new transfers is disabled")
		}
		m.mu.Unlock()
		return s.receiveOffer(ctx, r, offer)
	}
	if m.cfg.ReceiveMode == "off" {
		m.mu.Unlock()
		return nil, status.Error(codes.PermissionDenied, "receiving new transfers is disabled")
	}
	if len(m.jobs) >= maxRecords {
		m.mu.Unlock()
		return nil, status.Error(codes.ResourceExhausted, "too many session offers/history records")
	}
	pending := 0
	for _, r := range m.jobs {
		if r.saved.Session.State == "offered" {
			pending++
		}
	}
	if pending >= 32 {
		m.mu.Unlock()
		return nil, status.Error(codes.ResourceExhausted, "too many pending session offers")
	}
	if m.cfg.ReceiveMode == "automatic" && !m.availableReceiveSlotLocked() {
		m.mu.Unlock()
		return nil, status.Error(codes.ResourceExhausted, "receiver is busy; the transfer will retry automatically")
	}
	now := time.Now()
	r := &record{saved: savedRecord{Session: Session{ID: offer.Id, Label: offer.Label, Role: "receive", State: "offered", Source: source, Created: now, Updated: now, Participants: []Participant{}}, Capability: offer.Capability}}
	if err = m.persistLocked(r); err != nil {
		m.mu.Unlock()
		return nil, err
	}
	m.jobs[offer.Id] = r
	m.peers[source.ID] = source
	m.mu.Unlock()
	return s.receiveOffer(ctx, r, offer)
}

func (s *peerService) receiveOffer(ctx context.Context, r *record, offer *pb.SessionOffer) (*pb.SessionReply, error) {
	label := offer.SourceFolderLabel
	if label == "" {
		label = offer.Label
	}
	if err := s.manager.automaticReceive(ctx, r, label); err != nil {
		return nil, err
	}
	s.manager.mu.Lock()
	defer s.manager.mu.Unlock()
	return &pb.SessionReply{State: r.saved.Session.State}, nil
}

// authorizedLocked is used by every session control and data route. Legacy
// folder metadata is neither sufficient nor consulted for session access.
func (m *Manager) authorizedLocked(access *pb.SessionAccess) (*record, *Participant, error) {
	if access == nil || !validHex(access.Id, 16) || !validHex(access.Member, 16) || !validHex(access.Capability, 32) {
		return nil, nil, status.Error(codes.PermissionDenied, "missing session authorization")
	}
	r := m.jobs[access.Id]
	if r == nil || r.saved.Session.Role != "send" || !tokenEqual(r.saved.Capabilities[access.Member], access.Capability) {
		return nil, nil, status.Error(codes.PermissionDenied, "invalid session authorization")
	}
	participant := findParticipant(&r.saved.Session, access.Member)
	if participant == nil {
		return nil, nil, status.Error(codes.PermissionDenied, "device is not selected for this session")
	}
	if m.closed {
		return nil, nil, status.Error(codes.Unavailable, "GoSync is stopping")
	}
	return r, participant, nil
}
func (s *peerService) Poll(ctx context.Context, access *pb.SessionAccess) (*pb.SessionState, error) {
	m := s.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	r, p, err := m.authorizedLocked(access)
	if err != nil {
		return nil, err
	}
	if access.DestinationLabel != "" {
		if !validLabel(access.DestinationLabel) {
			return nil, status.Error(codes.InvalidArgument, "invalid destination label")
		}
		if p.Destination != access.DestinationLabel || p.State == "offered" || p.State == "canceled" {
			if p.Receipt == "" {
				p.State = "accepted"
			}
			p.Destination = access.DestinationLabel
			r.saved.Session.Updated = time.Now()
			if err = m.persistLocked(r); err != nil {
				return nil, err
			}
		}
	}
	return &pb.SessionState{State: r.saved.Session.State, FinalDigest: r.saved.Session.FinalDigest, FinishEpoch: r.saved.Session.FinishEpoch, SourceOrigin: r.saved.Origin, ReceiptDigest: p.Receipt}, nil
}
func (s *peerService) Acknowledge(ctx context.Context, receipt *pb.SessionReceipt) (*pb.SessionReply, error) {
	if receipt == nil {
		return nil, status.Error(codes.InvalidArgument, "missing receipt")
	}
	m := s.manager
	m.mu.Lock()
	r, _, err := m.authorizedLocked(receipt.Access)
	m.mu.Unlock()
	if err != nil {
		return nil, err
	}
	r.op.Lock()
	defer r.op.Unlock()
	m.mu.Lock()
	_, p, err := m.authorizedLocked(receipt.Access)
	if err != nil {
		m.mu.Unlock()
		return nil, err
	}
	session := m.copySessionLocked(r)
	if receipt.FinalDigest == "" || receipt.FinalDigest != session.FinalDigest || receipt.FinishEpoch != session.FinishEpoch || (session.State != "finalizing" && session.State != "complete") {
		m.mu.Unlock()
		return nil, status.Error(codes.FailedPrecondition, "final manifest changed; wait for a new finish request")
	}
	if session.State == "complete" && p.Receipt == receipt.FinalDigest {
		m.mu.Unlock()
		return &pb.SessionReply{State: "complete"}, nil
	}
	if p.Destination == "" {
		m.mu.Unlock()
		return nil, status.Error(codes.FailedPrecondition, "receiver has not accepted the offer")
	}
	m.mu.Unlock()
	r.engineMu.RLock()
	defer r.engineMu.RUnlock()
	if r.engine == nil {
		return nil, status.Error(codes.Unavailable, "session is stopping")
	}
	list, err := strictManifest(r.engine)
	if err != nil {
		return nil, err
	}
	digest, _, _, err := manifestDigest(list)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if digest != session.FinalDigest {
		r.saved.Session.FinalDigest = ""
		r.saved.FinalManifest = nil
		r.saved.Session.FinishEpoch++
		r.saved.Session.State = "watching"
		r.saved.Session.Error = "source changed during final verification; finish again when the download is done"
		for i := range r.saved.Session.Participants {
			r.saved.Session.Participants[i].Receipt = ""
			if r.saved.Session.Participants[i].Destination != "" {
				r.saved.Session.Participants[i].State = "accepted"
			}
		}
		if err = m.persistLocked(r); err != nil {
			return nil, err
		}
		return nil, status.Error(codes.FailedPrecondition, "source changed during final verification")
	}
	p = findParticipant(&r.saved.Session, receipt.Access.Member)
	p.Receipt = digest
	p.State = "complete"
	p.Error = ""
	complete := true
	for _, participant := range r.saved.Session.Participants {
		if participant.Receipt != digest {
			complete = false
		}
	}
	reply := "accepted"
	if complete {
		r.saved.Session.State = "complete"
		r.saved.Session.Error = ""
		reply = "complete"
	}
	r.saved.Session.Updated = time.Now()
	if err = m.persistLocked(r); err != nil {
		return nil, err
	}
	return &pb.SessionReply{State: reply}, nil
}
func (s *peerService) data(ctx context.Context) (*servers.Service, context.Context, func(), error) {
	md, _ := metadata.FromIncomingContext(ctx)
	value := func(key string) string {
		v := md.Get(key)
		if len(v) != 1 {
			return ""
		}
		return v[0]
	}
	access := &pb.SessionAccess{Id: value("x-gosync-session"), Member: value("x-gosync-member"), Capability: value("x-gosync-capability")}
	m := s.manager
	m.mu.Lock()
	r, p, err := m.authorizedLocked(access)
	if err == nil && (!r.running || terminal(r.saved.Session.State) || p.Destination == "") {
		err = status.Error(codes.FailedPrecondition, "session is not active and accepted")
	}
	var sessionCtx context.Context
	if err == nil {
		sessionCtx = r.ctx
	}
	m.mu.Unlock()
	if err != nil {
		return nil, nil, nil, err
	}
	r.engineMu.RLock()
	if r.engine == nil {
		r.engineMu.RUnlock()
		return nil, nil, nil, status.Error(codes.Unavailable, "session is stopping")
	}
	derived, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(sessionCtx, cancel)
	cleanup := func() { stop(); cancel(); r.engineMu.RUnlock() }
	return &servers.Service{Engine: r.engine, ChunkSize: m.cfg.BlockSize}, derived, cleanup, nil
}

type bidiContext[Req, Res any] struct {
	grpc.BidiStreamingServer[Req, Res]
	ctx context.Context
}

func (s *bidiContext[Req, Res]) Context() context.Context { return s.ctx }

type sendContext[Res any] struct {
	grpc.ServerStreamingServer[Res]
	ctx context.Context
}

func (s *sendContext[Res]) Context() context.Context { return s.ctx }
func (s *peerService) ExchangeManifest(stream pb.TransferSessionService_ExchangeManifestServer) error {
	service, ctx, done, err := s.data(stream.Context())
	if err != nil {
		return err
	}
	return runData(ctx, done, func() error {
		return service.ExchangeManifest(&bidiContext[pb.ManifestBatch, pb.ManifestBatch]{stream, ctx})
	})
}
func (s *peerService) ReadFile(req *pb.FileEntry, stream pb.TransferSessionService_ReadFileServer) error {
	service, ctx, done, err := s.data(stream.Context())
	if err != nil {
		return err
	}
	return runData(ctx, done, func() error { return service.ReadFile(req, &sendContext[pb.FileChunk]{stream, ctx}) })
}
func (s *peerService) ReadDelta(stream pb.TransferSessionService_ReadDeltaServer) error {
	service, ctx, done, err := s.data(stream.Context())
	if err != nil {
		return err
	}
	return runData(ctx, done, func() error { return service.ReadDelta(&bidiContext[pb.DeltaRequest, pb.FileChunk]{stream, ctx}) })
}
func (s *peerService) ReadRollingDelta(stream pb.TransferSessionService_ReadRollingDeltaServer) error {
	service, ctx, done, err := s.data(stream.Context())
	if err != nil {
		return err
	}
	return runData(ctx, done, func() error {
		return service.ReadRollingDelta(&bidiContext[pb.RollingDeltaRequest, pb.RollingDeltaChunk]{stream, ctx})
	})
}
func (s *peerService) ReadAppend(req *pb.AppendRequest, stream pb.TransferSessionService_ReadAppendServer) error {
	service, ctx, done, err := s.data(stream.Context())
	if err != nil {
		return err
	}
	return runData(ctx, done, func() error { return service.ReadAppend(req, &sendContext[pb.FileChunk]{stream, ctx}) })
}

var _ pb.TransferSessionServiceServer = (*peerService)(nil)

// Returning from the RPC handler closes the transport when the local session
// is canceled, including a peer stalled in Recv/Send. The engine read lock stays
// held until the delegate has observed transport cancellation and exited.
func runData(ctx context.Context, cleanup func(), run func() error) error {
	result := make(chan error, 1)
	go func() { defer cleanup(); result <- run() }()
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		// Cleanup cancels ctx after queuing the result. If both cases are
		// ready, preserve the completed RPC's status. Never wait for a
		// stalled delegate when cancellation came from the session.
		select {
		case err := <-result:
			return err
		default:
			return ctx.Err()
		}
	}
}
