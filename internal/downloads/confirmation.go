package downloads

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Domain separation and fixed-width fields bind a fresh answer to exactly
// one origin, receiver, job and signed final version. The digest comes from
// the receiver's own verified copy, never from the question.
func deliveryDigest(q *pb.DeliveryChallenge, origin string, digest []byte) []byte {
	b := []byte("GoSync delivery v1\x00" + origin + q.Holder + q.Job)
	b = binary.BigEndian.AppendUint64(b, q.Generation)
	b = append(b, digest...)
	hash := sha256.Sum256(append(b, q.Nonce...))
	return hash[:]
}

var errNotPublished = errors.New("no verified published copy")

// Confirm can only be invoked by the authenticated job origin. It is never
// forwarded and never treats the progress bitmap as evidence of storage.
func (s *service) Confirm(ctx context.Context, q *pb.DeliveryChallenge) (*pb.DeliveryProof, error) {
	id, err := remoteID(ctx)
	if err != nil {
		return nil, err
	}
	m := s.host
	if m.cfg.Signer == nil || m.cfg.Private || m.cfg.Lifetime.Temporary() || q.GetHolder() != m.cfg.Device.ID ||
		!validID(q.GetJob()) || len(q.GetNonce()) != sha256.Size || q.GetGeneration() == 0 {
		return nil, status.Error(codes.PermissionDenied, "delivery confirmation unavailable")
	}
	j := m.lookup(q.Job)
	if j == nil {
		return nil, status.Error(codes.NotFound, "unavailable download")
	}
	j.mu.Lock()
	r, p := j.rec, j.payload
	chunks := int((r.Header.Total + dm.ChunkSize - 1) / dm.ChunkSize)
	eligible := !j.history && j.issue == "" && !r.Private && len(r.Key) == 0 && r.Header.Origin == id && r.Header.eligible(q.Holder) &&
		m.sameNetwork(r.Header) && r.Header.Generation == q.Generation && r.State == dm.Complete &&
		r.FinalName != "" && p != nil && r.Move == nil && !r.Unresolved && len(r.Header.Digest) == sha256.Size &&
		j.local.Bytes == r.Header.Total && j.local.Verified.Count(0, chunks) == chunks
	j.mu.Unlock()
	if !eligible {
		return nil, status.Error(codes.FailedPrecondition, "copy not ready")
	}
	select {
	case m.verifiers <- struct{}{}:
		defer func() { <-m.verifiers }()
	default:
		return nil, status.Error(codes.ResourceExhausted, "verification busy")
	}
	if err = j.validatePublished(ctx, r, p); err != nil {
		return nil, status.Error(codes.FailedPrecondition, "copy unavailable")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.issue != "" || j.rec.State != dm.Complete || j.rec.Move != nil || j.payload != p || j.rec.Header.Generation != q.Generation ||
		!bytes.Equal(j.rec.Header.Digest, r.Header.Digest) || ctx.Err() != nil || m.ctx.Err() != nil {
		return nil, status.Error(codes.FailedPrecondition, "copy changed")
	}
	sig, err := ecdsa.SignASN1(rand.Reader, m.cfg.Signer, deliveryDigest(q, id, r.Header.Digest))
	if err != nil {
		return nil, status.Error(codes.Internal, "cannot confirm delivery")
	}
	return &pb.DeliveryProof{Signature: sig}, nil
}

func (j *job) validatePublished(ctx context.Context, r record, p *payload) error {
	// Keep file I/O away from the progress, transfer and registry locks.
	j.validationMu.Lock()
	defer j.validationMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := os.ReadFile(j.recordPath())
	if err != nil {
		return err
	}
	var saved record
	if json.Unmarshal(data, &saved) != nil || saved.State != dm.Complete || saved.Move != nil ||
		saved.FinalName != r.FinalName || saved.Assigned != r.Assigned || !bytes.Equal(saved.Signature, r.Signature) {
		return errNotPublished
	}
	before, err := p.evidence(ctx, r)
	if err != nil {
		return err
	}
	if j.validation == before {
		return nil
	}
	digest, err := p.digest(ctx, r.Header)
	if err != nil || !bytes.Equal(digest, r.Header.Digest) {
		return errNotPublished
	}
	after, err := p.evidence(ctx, r)
	if err != nil || before != after {
		return errNotPublished
	}
	j.validation = after
	return nil
}

// Each challenge checks the pinned directory, the published entry, every
// file and the signed chunk proofs. Reuse a full digest only while their
// identities, sizes, modification times AND kernel change times are intact.
func (p *payload) evidence(ctx context.Context, r record) ([sha256.Size]byte, error) {
	var token [sha256.Size]byte
	root, err := p.root(false)
	if err != nil {
		return token, err
	}
	defer root.Close()
	h := sha256.New()
	h.Write(r.Signature)
	stamp := func(info os.FileInfo) (diskID, error) {
		d, err := identityOfEntry(info)
		if err == nil {
			fmt.Fprintf(h, "/%d:%d:%d:%d:%d", d.Device, d.Inode, info.Size(), info.ModTime().UnixNano(), changed(info))
		}
		return d, err
	}
	info, err := root.Lstat(p.base)
	if err != nil {
		return token, err
	}
	id, err := stamp(info)
	if err != nil || info.IsDir() != (len(p.files) > 0) || r.PublishedID != (diskID{}) && id != r.PublishedID {
		return token, errNotPublished
	}
	for i := range p.files {
		if err := ctx.Err(); err != nil {
			return token, err
		}
		info, err = root.Lstat(p.name(i))
		if err != nil || !privateFile(info) {
			return token, errNotPublished
		}
		if _, err = stamp(info); err != nil {
			return token, err
		}
	}
	if r.Header.Total > 0 {
		info, err = os.Lstat(p.proofs)
		if err != nil || !privateFile(info) {
			return token, errNotPublished
		}
		if _, err = stamp(info); err != nil {
			return token, err
		}
	}
	copy(token[:], h.Sum(nil))
	return token, nil
}
