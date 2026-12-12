package downloads

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/statefile"
	pb "github.com/TypeTerrors/go_sync/proto"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

const reservationTTL = 24 * time.Hour

var errReservation = errors.New("destination not reserved")

type receipt struct {
	ID       string
	Revision uint64
	Expires  time.Time
}

// The map key is the public-key fingerprint. Both endpoints store a receipt
// before the origin may announce the unchanged signed manifest.
type reservation struct {
	receipt
	Origin   string
	Receiver string
}

func reservationProof(sender string, r *pb.DownloadReservation) []byte {
	return fmt.Appendf(nil, "gosync-destination-v1/%s/%s/%s/%s/%d/%t", sender, r.Receiver, fingerprint(r.JobKey), r.Destination, r.Revision, r.Change)
}

func (m *Manager) reservationPath() string { return filepath.Join(m.cfg.StateDir, "reservations.json") }

func (m *Manager) loadReservations() error {
	m.reservations = map[string]reservation{}
	b, err := os.ReadFile(m.reservationPath())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal(b, &m.reservations); err != nil {
		return err
	}
	if m.reservations == nil {
		return errors.New("invalid reservation file")
	}
	for key, r := range m.reservations {
		if !validID(key) || !validID(r.Origin) || !validID(r.Receiver) || !validID(r.ID) || r.Revision == 0 || r.Expires.IsZero() {
			return errors.New("invalid destination reservation")
		}
	}
	return nil
}

func (m *Manager) allowed(origin, id string, rev uint64) (location, error) {
	p := m.current()
	for _, e := range p.Entries {
		if e.ID == id && e.Revision == rev && slices.Contains(e.Senders, origin) && p.Mode != "off" {
			return e.location, nil
		}
	}
	return location{}, errors.New("permission or destination changed")
}

func (s *service) Reserve(ctx context.Context, r *pb.DownloadReservation) (*pb.DestinationAck, error) {
	origin, err := remoteID(ctx)
	if err != nil {
		return nil, err
	}
	m := s.host
	useDefault := r.GetChange() && r.Destination == "" && r.Revision == 0
	if r.GetReceiver() != m.cfg.Device.ID || origin == m.cfg.Device.ID || len(r.JobKey) != ed25519.PublicKeySize ||
		!useDefault && (!validID(r.Destination) || r.Revision == 0) || !ed25519.Verify(r.JobKey, reservationProof(origin, r), r.Signature) {
		return nil, status.Error(codes.InvalidArgument, "invalid destination request")
	}
	jobID := fingerprint(r.JobKey)
	var j *job
	if r.Change {
		j = m.lookup(jobID)
		if j == nil || m.current().Mode == "off" {
			return nil, status.Error(codes.FailedPrecondition, "receiver controls this copy")
		}
	}
	var loc location
	if useDefault {
		// Do not create folders on a remote request, especially for
		// manual offers. The local worker pins the inbox on acceptance.
		j.mu.Lock()
		loc = j.rec.Assigned
		j.mu.Unlock()
		if loc.Label != "Default inbox" {
			return nil, status.Error(codes.FailedPrecondition, "receiver controls this copy")
		}
	} else {
		loc, err = m.allowed(origin, r.Destination, r.Revision)
	}
	if err != nil {
		return nil, status.Error(codes.PermissionDenied, "permission or destination changed")
	}
	if !useDefault || loc.Volume != (diskID{}) {
		if _, err = m.bind(loc, false, 0); err != nil {
			return nil, status.Error(codes.FailedPrecondition, "location unavailable")
		}
	}
	if r.Change {
		if j.setLocation(ctx, loc, origin, false) != nil {
			return nil, status.Error(codes.FailedPrecondition, "receiver controls this copy")
		}
		return ack(r, loc, time.Time{}), nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if m.closed || m.forgotten[jobID] || m.jobs[jobID] != nil {
		return nil, status.Error(codes.FailedPrecondition, "job already handled")
	}
	now := time.Now()
	prior, exists := m.reservations[jobID]
	if exists && (prior.Origin != origin || prior.Receiver != r.Receiver || prior.ID != loc.ID || prior.Revision != loc.Revision) {
		return nil, status.Error(codes.AlreadyExists, "conflicting destination")
	}
	if !exists {
		active := 0
		for _, other := range m.reservations {
			if now.Before(other.Expires) {
				active++
			}
		}
		// Expiry releases capacity. Keep the small stale binding until
		// admission so a late relay can never select the default instead.
		if active >= maxJobs*2 || len(m.reservations) >= 1<<16 {
			return nil, status.Error(codes.ResourceExhausted, "too many pending destinations")
		}
	}
	if !exists || !now.Before(prior.Expires) {
		prior = reservation{receipt: receipt{ID: loc.ID, Revision: loc.Revision, Expires: now.Add(reservationTTL)}, Origin: origin, Receiver: r.Receiver}
		next := maps.Clone(m.reservations)
		next[jobID] = prior
		if err = statefile.Write(m.reservationPath(), next); err != nil {
			return nil, status.Error(codes.Internal, "cannot save reservation")
		}
		m.reservations = next
	}
	return ack(r, loc, prior.Expires), nil
}

func ack(r *pb.DownloadReservation, loc location, expiry time.Time) *pb.DestinationAck {
	return &pb.DestinationAck{Receiver: r.Receiver, Job: fingerprint(r.JobKey), Destination: loc.ID, Revision: loc.Revision, Label: loc.Label, ExpiresMs: expiry.UnixMilli()}
}

// Called with the registry locked. The public key has already passed exact
// manifest signature validation even when the supplying peer is an old relay.
func (m *Manager) resolveReservation(rec *record) error {
	binding, ok := m.reservations[fingerprint(rec.Header.Key)]
	if !ok {
		return nil
	}
	if binding.Origin != rec.Header.Origin || binding.Receiver != m.cfg.Device.ID {
		return errors.New("reservation identity mismatch")
	}
	loc, err := m.allowed(binding.Origin, binding.ID, binding.Revision)
	if err != nil || !time.Now().Before(binding.Expires) {
		rec.Unresolved = true
		rec.Assigned = location{ID: binding.ID, Revision: binding.Revision, Label: "Needs folder"}
		rec.Folder = ""
		if rec.State != dm.Offered {
			rec.State = dm.NeedsFolder
		}
		rec.Error = "Destination expired or permission changed. Choose a local folder."
		return nil
	}
	if rec.Folder == "" {
		rec.Assigned = loc
		rec.Folder = loc.Folder
	} else {
		rec.Move = newMove(loc, false)
	}
	return nil
}

// After the durable job record exists it is the binding, including when it
// is waiting for manual approval or for the user to resolve a failed choice.
func (m *Manager) consumeReservation(id string) {
	if _, ok := m.reservations[id]; ok {
		delete(m.reservations, id)
		// A stale copy on disk is harmless. The durable job or its
		// forgotten ID takes precedence during replay.
		_ = statefile.Write(m.reservationPath(), m.reservations)
	}
}

func (j *job) requestChoice(ctx context.Context, receiver string, d dm.Choice, change bool) (*pb.DestinationAck, error) {
	_, client, err := j.host.direct(receiver)
	if err != nil {
		return nil, err
	}
	j.mu.Lock()
	h, key := j.rec.Header, j.rec.Key
	j.mu.Unlock()
	if len(key) != ed25519.PrivateKeySize || !h.eligible(receiver) || h.Origin != j.host.cfg.Device.ID {
		return nil, errors.New("only the origin can request this destination")
	}
	r := &pb.DownloadReservation{Receiver: receiver, JobKey: h.Key, Destination: d.ID, Revision: d.Revision, Change: change}
	r.Signature = ed25519.Sign(key, reservationProof(h.Origin, r))
	var actual peer.Peer
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	a, err := client.Reserve(ctx, r, grpc.Peer(&actual))
	if err != nil {
		switch status.Code(err) {
		case codes.PermissionDenied:
			return nil, errors.New("permission changed, choose again")
		case codes.FailedPrecondition:
			if change {
				return nil, errors.New("move not applied, check the receiver’s choice or folder")
			}
			return nil, errors.New("location unavailable or copy already handled")
		case codes.AlreadyExists:
			return nil, errors.New("different location already reserved")
		}
		return nil, errors.New("receiver did not confirm the destination")
	}
	if !authenticated(ctx, &actual, receiver) || a.GetReceiver() != receiver || a.Job != j.id || a.Destination != d.ID || a.Revision != d.Revision || (!validLabel(a.Label) && !(change && d.ID == "" && a.Label == "Default inbox")) || (!change && a.ExpiresMs <= 0) {
		return nil, errors.New("invalid destination confirmation")
	}
	return a, nil
}

// No registry lock is held during network I/O. The normal job control path
// can cancel this work. Each success is checkpointed before proceeding.
func (j *job) reserveAll(ctx context.Context) error {
	j.mu.Lock()
	routes := maps.Clone(j.rec.Routes)
	j.mu.Unlock()
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(6)
	for id, d := range routes {
		group.Go(func() error {
			a, err := j.requestChoice(ctx, id, d, false)
			if err != nil {
				return fmt.Errorf("%w · %.8s · %w", errReservation, id, err)
			}
			j.mu.Lock()
			defer j.mu.Unlock()
			if j.rec.Receipts == nil {
				j.rec.Receipts = make(map[string]receipt)
			}
			j.rec.Receipts[id] = receipt{ID: d.ID, Revision: d.Revision, Expires: time.UnixMilli(a.ExpiresMs)}
			d.Label = a.Label
			j.rec.Routes[id] = d
			return j.saveLocked()
		})
	}
	return group.Wait()
}
