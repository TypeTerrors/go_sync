package downloads

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/protobuf/proto"
)

// Publish a real fixture with signed ranges, then reopen it as the receiving
// service with a separate certificate and no access to the job signing key.
func confirmationFixture(t *testing.T) (*service, context.Context, *peer.Peer, *pb.DeliveryChallenge, *job) {
	t.Helper()
	cfg := testConfig(t)
	ctx, origin := testSender(t, "source")
	cfg.Device.ID = origin
	m := openTest(t, cfg)
	input := filepath.Join(t.TempDir(), "example.bin")
	if err := os.WriteFile(input, bytes.Repeat([]byte{47}, dm.ChunkSize+19), 0600); err != nil {
		t.Fatal(err)
	}
	id := addTest(t, m, input)
	waitJob(t, m, id, finished)
	m.Close()
	j := m.lookup(id)
	j.rec.Key = nil
	j.rec.Source = ""
	if err := j.saveLocked(); err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{Raw: []byte("holder"), PublicKey: &key.PublicKey}
	chain := []*x509.Certificate{cert}
	remote := &peer.Peer{AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{PeerCertificates: chain, VerifiedChains: [][]*x509.Certificate{chain}}}}
	cfg.Device.ID = fingerprint(cert.Raw)
	cfg.Signer = key
	holder := openTest(t, cfg)
	q := &pb.DeliveryChallenge{Job: id, Holder: cfg.Device.ID, Generation: j.rec.Header.Generation, Nonce: make([]byte, 32)}
	rand.Read(q.Nonce)
	return &service{host: holder}, ctx, remote, q, holder.lookup(id)
}

func TestConfirmationBoundToTransferAndHolder(t *testing.T) {
	s, ctx, remote, q, j := confirmationFixture(t)
	proof, err := s.Confirm(ctx, q)
	if err != nil || !verifiedAnswer(ctx, remote, q, proof, j.rec.Header) {
		t.Fatalf("expected receipt: %v", err)
	}
	wrong, _ := testSender(t, "other")
	for _, who := range []context.Context{t.Context(), wrong} {
		if _, err = s.Confirm(who, q); err == nil {
			t.Fatal("unauthenticated or unrelated request accepted")
		}
	}
	for _, change := range []func(*pb.DeliveryChallenge){
		func(c *pb.DeliveryChallenge) { c.Nonce[0] ^= 1 },
		func(c *pb.DeliveryChallenge) { c.Generation++ },
		func(c *pb.DeliveryChallenge) { c.Holder = fingerprint([]byte("stranger")) },
		func(c *pb.DeliveryChallenge) { c.Job = fingerprint([]byte("another")) },
	} {
		altered := proto.Clone(q).(*pb.DeliveryChallenge)
		change(altered)
		if verifiedAnswer(ctx, remote, altered, proof, j.rec.Header) {
			t.Fatal("replay accepted")
		}
		if bytes.Equal(q.Nonce, altered.Nonce) {
			if _, err := s.Confirm(ctx, altered); err == nil {
				t.Fatal("unrelated challenge accepted")
			}
		}
	}
	h := j.rec.Header
	h.Digest = bytes.Repeat([]byte{1}, 32)
	if verifiedAnswer(ctx, remote, q, proof, h) {
		t.Fatal("wrong digest")
	}
	proof.Signature[0] ^= 1
	if verifiedAnswer(ctx, remote, q, proof, j.rec.Header) {
		t.Fatal("bad signature")
	}
}

func TestConfirmationRequiresCurrentPublication(t *testing.T) {
	for _, reason := range []string{"changed", "removed", "replaced", "volume", "proof", "record", "move", "incomplete", "unapproved", "transient", "offline"} {
		t.Run(reason, func(t *testing.T) {
			s, ctx, _, q, j := confirmationFixture(t)
			if _, err := s.Confirm(ctx, q); err != nil {
				t.Fatal(err)
			}
			path := j.snapshot().Path
			var err error
			switch reason {
			case "changed":
				info, e := os.Stat(path)
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(path, bytes.Repeat([]byte{1}, int(info.Size())), 0600); e != nil {
					t.Fatal(e)
				}
				err = os.Chtimes(path, info.ModTime(), info.ModTime())
			case "removed":
				err = os.Rename(path, path+".moved")
			case "replaced":
				original, e := os.ReadFile(path)
				if e != nil {
					t.Fatal(e)
				}
				if e = os.Rename(path, path+".old"); e != nil {
					t.Fatal(e)
				}
				err = os.WriteFile(path, original, 0600)
			case "volume":
				folder := filepath.Dir(path)
				if e := os.Rename(folder, folder+".old"); e != nil {
					t.Fatal(e)
				}
				err = os.Mkdir(folder, 0700)
			case "proof":
				err = os.Truncate(j.payload.proofs, 0)
			case "record":
				err = os.Rename(j.recordPath(), j.recordPath()+".away")
			case "move":
				j.rec.Move = &moveIntent{}
			case "incomplete":
				j.local.Verified.Clear(0)
			case "unapproved":
				j.rec.State = dm.Offered
			case "transient":
				s.host.cfg.Lifetime = peerprofile.NewLifetime(true, func() {})
			case "offline":
				s.host.cancel()
			}
			if err != nil {
				t.Fatal(err)
			}
			rand.Read(q.Nonce)
			if _, err := s.Confirm(ctx, q); err == nil {
				t.Fatal("confirmed unsafe copy")
			}
		})
	}
}

func TestForwardedLegacyAndStaleProgressNeverProveDelivery(t *testing.T) {
	now := time.Now()
	for _, r := range []report{
		{seen: now, progress: dm.Progress{Peer: dm.Peer{Role: "service", Handoff: true}, State: dm.Complete}},
		{seen: now, direct: &link{}, progress: dm.Progress{State: dm.Complete}},
		{seen: now.Add(-offlineAfter), direct: &link{}, progress: dm.Progress{Peer: dm.Peer{Role: "service", Handoff: true}, State: dm.Complete}},
		{seen: now, direct: &link{}, progress: dm.Progress{Peer: dm.Peer{Role: "interactive", Handoff: true}, State: dm.Complete}},
		{seen: now, direct: &link{}, progress: dm.Progress{Peer: dm.Peer{Role: "service", Handoff: true}, State: dm.Moving}},
	} {
		if r.canConfirm(now) {
			t.Fatal("unverified candidate accepted", r)
		}
	}
}

func TestExplicitHandoffNeedsEachHolder(t *testing.T) {
	now := time.Now()
	complete := report{seen: now, direct: &link{}, progress: dm.Progress{Peer: dm.Peer{Role: peerprofile.Service, Handoff: true}, State: dm.Complete}}
	j := job{
		rec:           record{Shared: true, Key: []byte("origin"), Header: manifest{Targets: []string{"a", "b"}}, Routes: map[string]dm.Choice{"b": {ID: "movies"}}},
		remote:        map[string]report{"a": complete, "b": complete},
		confirmations: map[string]time.Time{"a": now},
	}
	if d := j.deliveryLocked(now); d.Missing != 1 || d.Confirmed() {
		t.Fatal("one direct receipt covered two devices", d)
	}
	j.confirmations["b"] = now
	if d := j.deliveryLocked(now); !d.Confirmed() || len(d.Holders) != 2 {
		t.Fatal("missing proof", d)
	}
	j.rec.Header.Targets = nil
	delete(j.remote, "b")
	if d := j.deliveryLocked(now); d.Confirmed() || d.Offline != 1 || d.Missing != 1 {
		t.Fatal("automatic job forgot a named destination", d)
	}
	j.rec.Routes = nil
	if !j.deliveryLocked(now).Confirmed() {
		t.Fatal("automatic handoff lost its one-service default")
	}
}
