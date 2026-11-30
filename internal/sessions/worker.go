package sessions

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/TypeTerrors/go_sync/internal/servers"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (m *Manager) run(r *record) {
	ctx := r.ctx
	var watchDone, offersDone chan struct{}
	m.mu.Lock()
	role := r.saved.Session.Role
	m.mu.Unlock()
	if role == "send" {
		watchDone = make(chan struct{})
		go func() { defer close(watchDone); r.engine.Watch(ctx, m.cfg.Interval) }()
		offersDone = make(chan struct{})
		go func() {
			defer close(offersDone)
			timer := time.NewTimer(0)
			defer timer.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
				}
				if err := m.offerPeers(ctx, r); err != nil && ctx.Err() == nil {
					m.setProblem(r, err)
				}
				timer.Reset(m.cfg.Interval)
			}
		}()
	}
	defer func() {
		r.cancel()
		if watchDone != nil {
			<-watchDone
		}
		if offersDone != nil {
			<-offersDone
		}
		r.engineMu.Lock()
		metrics := r.engine.Metrics()
		if r.engine != nil {
			_ = r.engine.Close()
			r.engine = nil
		}
		r.engineMu.Unlock()
		m.mu.Lock()
		r.saved.Session.Metrics = metrics
		if err := m.persistLocked(r); err != nil {
			r.saved.Session.Error = "cannot save session shutdown: " + err.Error()
		}
		r.running = false
		close(r.done)
		m.mu.Unlock()
	}()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		r.op.Lock()
		m.mu.Lock()
		s := m.copySessionLocked(r)
		m.mu.Unlock()
		if terminal(s.State) {
			r.op.Unlock()
			return
		}
		select {
		case m.scanSlots <- struct{}{}:
		case <-ctx.Done():
			r.op.Unlock()
			return
		}
		var err error
		if role == "send" {
			err = m.scanSource(r)
		} else {
			err = m.receiveStep(ctx, r)
		}
		<-m.scanSlots
		if err != nil && ctx.Err() == nil {
			if expectedTransferRetry(err) {
				m.mu.Lock()
				if !terminal(r.saved.Session.State) {
					r.saved.Session.State = "watching"
					r.saved.Session.Error = ""
					r.saved.Session.Updated = time.Now()
				}
				m.mu.Unlock()
			} else {
				m.setProblem(r, err)
			}
		}
		r.op.Unlock()
		timer.Reset(m.cfg.Interval)
	}
}

// A cooperative payload yield or a changed source revision is a normal next
// pass, not a broken receiver. Keep the allowlist narrow: local basis edits,
// storage/permission failures, corrupt payload and connection loss remain
// attention items even when another layer marks them retryable.
func expectedTransferRetry(err error) bool {
	// Reconcile wraps failures with the relative filename. Inspect the original
	// status, rather than matching a filename-prefixed, human-readable error.
	var original interface{ GRPCStatus() *status.Status }
	if !errors.As(err, &original) {
		return false
	}
	s := original.GRPCStatus()
	if s == nil {
		return false
	}
	if s.Code() == codes.Aborted {
		switch s.Message() {
		case "transfer quantum reached; resume next pass", "revision changed",
			"source shrank or changed type", "source changed during transfer",
			"source changed during suffix read", "source prefix changed; retry a newer revision",
			"file changed during read: EOF", "file changed during read: unexpected EOF":
			return true
		}
	}
	if s.Code() == codes.FailedPrecondition {
		switch s.Message() {
		case "final manifest changed; wait for a new finish request", "source changed during final verification":
			return true
		}
	}
	return false
}
func (m *Manager) setProblem(r *record, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// A receiver-side content error must stay visible. Network errors remain
	// retryable and do not revoke locally accepted destination permissions.
	state := "attention"
	if terminal(r.saved.Session.State) || r.saved.Session.State == state && r.saved.Session.Error == err.Error() {
		return
	}
	r.saved.Session.State = state
	r.saved.Session.Error = err.Error()
	r.saved.Session.Updated = time.Now()
	if persistErr := m.persistLocked(r); persistErr != nil {
		r.saved.Session.Error += "; cannot save session: " + persistErr.Error()
	}
}
func (m *Manager) scanSource(r *record) error {
	list, err := r.engine.Manifest()
	if err != nil {
		return err
	}
	digest, count, size, err := manifestDigest(list)
	if err != nil {
		return err
	}
	m.mu.Lock()
	s := &r.saved.Session
	s.Files = count
	s.Bytes = size
	s.Metrics = r.engine.Metrics()
	if s.FinalDigest != "" && digest != s.FinalDigest {
		s.FinalDigest = ""
		s.FinishEpoch++
		s.State = "watching"
		s.Error = "source changed during final verification; finish again when the download is done"
		r.saved.FinalManifest = nil
		for i := range s.Participants {
			s.Participants[i].Receipt = ""
			if s.Participants[i].Destination != "" {
				s.Participants[i].State = "accepted"
			}
		}
		if err = m.persistLocked(r); err != nil {
			m.mu.Unlock()
			return err
		}
	} else if s.State == "attention" && s.FinalDigest == "" {
		s.State = "watching"
		s.Error = ""
	}
	m.mu.Unlock()
	return nil
}

// Retrying unavailable receivers must not hold the local lifecycle lock or
// postpone observing source changes while final verification is pending.
func (m *Manager) offerPeers(ctx context.Context, r *record) error {
	m.mu.Lock()
	if terminal(r.saved.Session.State) {
		m.mu.Unlock()
		return nil
	}
	local := m.copySessionLocked(r)
	caps := make(map[string]string, len(r.saved.Capabilities))
	for id, capability := range r.saved.Capabilities {
		caps[id] = capability
	}
	m.mu.Unlock()
	for _, participant := range local.Participants {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		conn, dialErr := grpc.NewClient(participant.Peer.Address, m.cfg.DialOptions...)
		var reply *pb.SessionReply
		if dialErr == nil {
			remote := pb.NewTransferSessionServiceClient(conn)
			var device *pb.SessionDevice
			device, dialErr = remote.Device(callCtx, &pb.Empty{})
			if dialErr == nil && (device.Id != participant.Peer.ID || device.Protocol != Protocol) {
				dialErr = fmt.Errorf("receiving endpoint identity changed; refresh devices")
			}
			if dialErr == nil {
				reply, dialErr = remote.Offer(callCtx, &pb.SessionOffer{Id: local.ID, Label: local.Label, Source: m.deviceMessage(), Capability: caps[participant.Peer.ID], SourceFolderLabel: filepath.Base(local.Folder)})
			}
			conn.Close()
		}
		cancel()
		m.mu.Lock()
		target := findParticipant(&r.saved.Session, participant.Peer.ID)
		if target != nil {
			previous := *target
			if dialErr != nil {
				target.Error = dialErr.Error()
			} else {
				target.Error = ""
				if target.Receipt == "" {
					if reply.State == "offered" {
						target.State = "offered"
					} else if reply.State == "canceled" {
						target.State = "canceled"
					} else {
						target.State = "accepted"
					}
				}
			}
			if *target != previous {
				r.saved.Session.Updated = time.Now()
				if saveErr := m.persistLocked(r); saveErr != nil {
					m.mu.Unlock()
					return saveErr
				}
			}
		}
		m.mu.Unlock()
	}
	return nil
}
func findParticipant(s *Session, id string) *Participant {
	for i := range s.Participants {
		if s.Participants[i].Peer.ID == id {
			return &s.Participants[i]
		}
	}
	return nil
}
func (m *Manager) receiveStep(ctx context.Context, r *record) error {
	m.mu.Lock()
	s := m.copySessionLocked(r)
	capability := r.saved.Capability
	self := m.device.ID
	m.mu.Unlock()
	callCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	conn, err := grpc.NewClient(s.Source.Address, m.cfg.DialOptions...)
	if err != nil {
		return err
	}
	defer conn.Close()
	client := pb.NewTransferSessionServiceClient(conn)
	device, err := client.Device(callCtx, &pb.Empty{})
	if err != nil {
		return err
	}
	if device.Id != s.Source.ID || device.Protocol != Protocol {
		return fmt.Errorf("sending endpoint identity changed; refresh devices")
	}
	access := &pb.SessionAccess{Id: s.ID, Member: self, Capability: capability, DestinationLabel: filepath.Base(s.Folder)}
	state, err := client.Poll(callCtx, access)
	if err != nil {
		return err
	}
	if state.State == "canceled" {
		m.mu.Lock()
		r.saved.Session.State = "interrupted"
		r.saved.Session.Error = "sender canceled the session; waiting for it to resume"
		r.saved.Session.Updated = time.Now()
		err = m.persistLocked(r)
		m.mu.Unlock()
		return err
	}
	if !validHex(state.SourceOrigin, 16) {
		return fmt.Errorf("source did not advertise a valid authoritative revision identity")
	}
	if err = r.engine.Scan(); err != nil {
		return fmt.Errorf("receiver folder changed: %w; restore the received contents before resuming", err)
	}
	if state.State == "complete" {
		if err = verifyReplica(r.engine); err != nil {
			return err
		}
		list, listErr := r.engine.Manifest()
		if listErr != nil {
			return listErr
		}
		digest, _, _, digestErr := manifestDigest(list)
		if digestErr != nil {
			return digestErr
		}
		if state.FinalDigest == "" || state.FinalDigest != s.FinalDigest || state.FinishEpoch != s.FinishEpoch || digest != state.FinalDigest {
			return fmt.Errorf("source completed without this receiver's matching verified final manifest")
		}
		m.mu.Lock()
		r.saved.Session.State = "complete"
		r.saved.Session.Error = ""
		r.saved.Session.Updated = time.Now()
		err = m.persistLocked(r)
		m.mu.Unlock()
		return err
	}
	// A durably acknowledged receipt does not require rehashing the entire
	// folder every poll while another receiver is offline. Global completion
	// still performs an uncached local verification before this job retires.
	if state.FinalDigest != "" && state.ReceiptDigest == state.FinalDigest && s.FinalDigest == state.FinalDigest && s.FinishEpoch == state.FinishEpoch {
		m.mu.Lock()
		r.saved.Session.State = "verifying"
		r.saved.Session.Error = ""
		m.mu.Unlock()
		return nil
	}
	// No receiver watcher originates edits. Reconcile also performs an uncached
	// per-path check immediately before publication, rejecting racing local edits.
	adapter := &sessionClient{peer: client, access: access, origin: state.SourceOrigin}
	if err = r.engine.Reconcile(callCtx, adapter); err != nil {
		return err
	}
	list, err := r.engine.Manifest()
	if err != nil {
		return err
	}
	digest, count, size, err := manifestDigest(list)
	if err != nil {
		return err
	}
	m.mu.Lock()
	r.saved.Session.State = "watching"
	r.saved.Session.Error = ""
	r.saved.Session.Files = count
	r.saved.Session.Bytes = size
	r.saved.Session.Metrics = r.engine.Metrics()
	r.saved.Session.Updated = time.Now()
	m.mu.Unlock()
	if state.FinalDigest == "" {
		return nil
	}
	if !validHex(state.FinalDigest, 32) || state.FinishEpoch == 0 {
		return fmt.Errorf("invalid final manifest identity")
	}
	if digest != state.FinalDigest {
		return nil
	} // The source may still be publishing its final announced revision.
	issues, err := r.engine.Verify()
	if err != nil {
		return err
	}
	if len(issues) > 0 {
		return fmt.Errorf("final receiver verification failed: %s: %s", issues[0].Path, issues[0].Problem)
	}
	// Persist the exact verified receipt before asking the source to acknowledge
	// it. A restart may repeat the request, but cannot synthesize a new receipt.
	m.mu.Lock()
	r.saved.Session.State = "verifying"
	r.saved.Session.FinalDigest = digest
	r.saved.Session.FinishEpoch = state.FinishEpoch
	r.saved.FinalManifest = list
	err = m.persistLocked(r)
	m.mu.Unlock()
	if err != nil {
		return err
	}
	reply, err := client.Acknowledge(callCtx, &pb.SessionReceipt{Access: access, FinalDigest: digest, FinishEpoch: state.FinishEpoch})
	if err != nil {
		return err
	}
	if reply.State != "accepted" && reply.State != "complete" {
		return fmt.Errorf("source did not acknowledge the verified receipt")
	}
	m.mu.Lock()
	r.saved.Session.State = "verifying"
	if reply.State == "complete" {
		r.saved.Session.State = "complete"
	}
	r.saved.Session.Error = ""
	r.saved.Session.Updated = time.Now()
	err = m.persistLocked(r)
	m.mu.Unlock()
	return err
}

func verifyReplica(e *servers.Engine) error {
	issues, err := e.Verify()
	if err != nil {
		return err
	}
	if len(issues) > 0 {
		return fmt.Errorf("receiver changed: %s: %s", issues[0].Path, issues[0].Problem)
	}
	return nil
}
