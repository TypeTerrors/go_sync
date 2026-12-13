package downloads

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"slices"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
)

func (m *Manager) intendsToShare(h manifest, routes map[string]dm.Choice) bool {
	if m.cfg.Private {
		return false
	}
	if len(h.Targets) > 0 || len(routes) > 0 {
		return true
	}
	for _, p := range m.peers() {
		if p.Online && p.Mode != "off" {
			return true
		}
	}
	return false
}

const confirmationAge = 15 * time.Second

func (r report) canConfirm(now time.Time) bool {
	return r.direct != nil && r.progress.State == dm.Complete && r.progress.Role == peerprofile.Service &&
		r.progress.Handoff && now.Sub(r.seen) < offlineAfter
}

// A service that happens to be online cannot stand in for a specific
// recipient. With no targets or routes the usual one-service handoff holds.
func (r record) requiredReceivers() map[string]bool {
	required := make(map[string]bool, len(r.Header.Targets)+len(r.Routes))
	for _, id := range r.Header.Targets {
		required[id] = true
	}
	for id := range r.Routes {
		required[id] = true
	}
	return required
}

func (j *job) deliveryLocked(now time.Time) dm.Delivery {
	if len(j.rec.Key) == 0 || j.rec.Private || j.history {
		return dm.Delivery{}
	}
	d := dm.Delivery{Shared: j.rec.Shared}
	required := j.rec.requiredReceivers()
	for id, r := range j.remote {
		if id == j.rec.Header.Origin {
			continue
		}
		switch {
		case now.Sub(r.seen) >= offlineAfter:
			d.Offline++
		case r.progress.State != dm.Complete:
			d.Pending++
		case r.canConfirm(now) && now.Sub(j.confirmations[id]) < confirmationAge:
			d.Holders = append(d.Holders, id)
		}
	}
	for id := range required {
		if _, known := j.remote[id]; !known {
			d.Offline++
		}
	}
	for _, id := range d.Holders {
		delete(required, id)
	}
	d.Missing = len(required)
	slices.Sort(d.Holders)
	return d
}

type holder struct {
	id     string
	client pb.DownloadServiceClient
}

func (j *job) candidatesLocked(now time.Time) []holder {
	var options []holder
	if !j.rec.Shared || j.rec.Private || j.history || j.rec.State != dm.Complete || len(j.rec.Key) == 0 || len(j.rec.Header.Digest) != sha256.Size {
		return nil
	}
	for id, r := range j.remote {
		if r.canConfirm(now) && j.rec.Header.eligible(id) {
			options = append(options, holder{id, r.direct.client})
		}
	}
	// Query the most recently verified holder first when closing a terminal.
	slices.SortFunc(options, func(a, b holder) int { return j.confirmations[b.id].Compare(j.confirmations[a.id]) })
	return options
}

func verifiedAnswer(ctx context.Context, remote *peer.Peer, q *pb.DeliveryChallenge, proof *pb.DeliveryProof, h manifest) bool {
	if proof == nil || !authenticated(ctx, remote, q.Holder) {
		return false
	}
	tlsInfo := remote.AuthInfo.(credentials.TLSInfo)
	key, ok := tlsInfo.State.PeerCertificates[0].PublicKey.(*ecdsa.PublicKey)
	return ok && ecdsa.VerifyASN1(key, deliveryDigest(q, h.Origin, h.Digest), proof.Signature)
}

func (j *job) confirm(ctx context.Context, h manifest, receiver holder) bool {
	start := time.Now()
	q := &pb.DeliveryChallenge{Job: j.id, Holder: receiver.id, Generation: h.Generation, Nonce: make([]byte, sha256.Size)}
	rand.Read(q.Nonce)
	var remote peer.Peer
	reply, err := receiver.client.Confirm(ctx, q, grpc.Peer(&remote))
	ok := err == nil && ctx.Err() == nil && verifiedAnswer(ctx, &remote, q, reply, h)
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.rec.State != dm.Complete || j.rec.Header.Generation != h.Generation || !bytes.Equal(j.rec.Header.Digest, h.Digest) ||
		!j.remote[receiver.id].canConfirm(time.Now()) {
		return false
	}
	if ok {
		if j.confirmations == nil {
			j.confirmations = map[string]time.Time{}
		}
		j.confirmations[receiver.id] = time.Now()
	} else if j.confirmations[receiver.id].Before(start) {
		delete(j.confirmations, receiver.id)
	}
	return ok
}

// Polling file availability must never hold up the progress feed or the
// interface. Bound concurrent remote proof requests across all downloads.
func (m *Manager) monitorDeliveries() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case now := <-t.C:
			for _, j := range m.list() {
				j.mu.Lock()
				if j.loaded || j.probing || now.Sub(j.lastProbe) < 5*time.Second {
					j.mu.Unlock()
					continue
				}
				options := j.candidatesLocked(now)
				h := j.rec.Header
				if len(options) > 0 {
					select {
					case m.probes <- struct{}{}:
						j.probing = true
						m.network.Go(func() {
							defer func() {
								j.mu.Lock()
								j.probing = false
								j.lastProbe = time.Now()
								j.mu.Unlock()
								<-m.probes
							}()
							for _, receiver := range options {
								if m.ctx.Err() != nil {
									return
								}
								// Large payloads can require a full verification on first contact.
								ctx, cancel := context.WithTimeout(m.ctx, 30*time.Minute)
								j.confirm(ctx, h, receiver)
								cancel()
							}
						})
					default:
					}
				}
				j.mu.Unlock()
			}
		}
	}
}

// CheckExit uses fresh challenges for every shared job. Cached badges,
// forwarded progress and a local 100% can never authorize the final exit.
func (m *Manager) CheckExit(ctx context.Context, terminal string) (dm.ExitReport, error) {
	report := dm.ExitReport{}
	if m.cfg.Lifetime.ReserveDetach(terminal) {
		report.Detached = true
		return report, nil
	}
	for _, j := range m.list() {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		j.mu.Lock()
		r, history := j.rec, j.history
		options := j.candidatesLocked(time.Now())
		j.mu.Unlock()
		switch {
		case history || r.State == dm.Canceled:
			continue
		case r.State != dm.Complete:
			report.Unfinished++
		case !r.Shared:
			report.Local++
		default:
			required := r.requiredReceivers()
			verified := false
			for _, receiver := range options {
				if len(required) > 0 && !required[receiver.id] {
					continue
				}
				probe, cancel := context.WithTimeout(ctx, 3*time.Second)
				ok := j.confirm(probe, r.Header, receiver)
				cancel()
				if ok {
					delete(required, receiver.id)
					if len(required) == 0 {
						verified = true
						break
					}
				}
			}
			if verified {
				report.Delivered++
			} else {
				report.Unconfirmed++
			}
		}
	}
	return report, ctx.Err()
}
