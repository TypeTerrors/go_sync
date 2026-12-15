package downloads

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/statefile"
	"github.com/TypeTerrors/go_sync/internal/testfs"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/protobuf/proto"
)

// The full transport exercises live in cmd/server. Inject a verified TLS
// identity here so we can control the exact order of reserve, restart and
// late manifest delivery without changing any production clock.
func testSender(t *testing.T, raw string) (context.Context, string) {
	cert := &x509.Certificate{Raw: []byte(raw)}
	chain := []*x509.Certificate{cert}
	auth := credentials.TLSInfo{State: tls.ConnectionState{PeerCertificates: chain, VerifiedChains: [][]*x509.Certificate{chain}}}
	return peer.NewContext(t.Context(), &peer.Peer{AuthInfo: auth}), fingerprint(cert.Raw)
}

func TestReservationExpiryBoundary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const limit = 24 * time.Hour
		if reservationTTL != limit {
			t.Fatalf("unexpected lifetime %v", reservationTTL)
		}
		cfg := testConfig(t)
		m := openTest(t, cfg)
		origin := fingerprint([]byte("origin"))
		d := editBook(t, m, dm.DestinationRequest{Action: "add", Path: t.TempDir(), Label: "Media", Senders: []string{origin}}).Entries[0]
		h := manifest{Origin: origin, Key: []byte("job")}
		for _, age := range []time.Duration{limit - 1, limit, limit + 1} {
			m.reservations[fingerprint(h.Key)] = reservation{
				Origin: origin, Receiver: cfg.Device.ID,
				receipt: receipt{ID: d.ID, Revision: d.Revision, Expires: time.Now().Add(limit - age)},
			}
			r := record{Header: h, Folder: cfg.Folder, State: dm.Queued}
			if err := m.resolveReservation(&r); err != nil {
				t.Fatal(err)
			}
			if age < limit {
				if r.Unresolved || r.Move == nil || r.Folder != cfg.Folder {
					t.Fatal("valid destination did not schedule a move")
				}
			} else if !r.Unresolved || r.State != dm.NeedsFolder || r.Folder != "" || r.Move != nil {
				t.Fatal("expired destination fell back to the inbox")
			}
		}
	})
}

func TestReservationOwnershipRetryAndExpiry(t *testing.T) {
	for _, scenario := range []string{"expiry", "revoke", "success", "complete"} {
		t.Run(scenario, func(t *testing.T) {
			cfg := testConfig(t)
			m := openTest(t, cfg)
			s := service{host: m}
			ctx, origin := testSender(t, "origin")
			other, impostor := testSender(t, "impostor")
			folder := t.TempDir()
			d := editBook(t, m, dm.DestinationRequest{Action: "add", Path: folder, Label: "Media", Senders: []string{origin}}).Entries[0]
			pub, key, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			jobID := fingerprint(pub)
			r := &pb.DownloadReservation{JobKey: pub, Receiver: cfg.Device.ID, Destination: d.ID, Revision: d.Revision}
			r.Signature = ed25519.Sign(key, reservationProof(origin, r))
			for _, bad := range []context.Context{t.Context(), other} {
				if _, err := s.Reserve(bad, r); err == nil {
					t.Fatal("accepted missing or wrong identity")
				}
			}
			altered := proto.Clone(r).(*pb.DownloadReservation)
			altered.Revision++
			if _, err := s.Reserve(ctx, altered); err == nil {
				t.Fatal("accepted altered request")
			}
			altered.Signature = ed25519.Sign(key, reservationProof(origin, altered))
			if _, err := s.Reserve(ctx, altered); err == nil {
				t.Fatal("accepted stale revision")
			}
			ack, err := s.Reserve(ctx, r)
			if err != nil || ack.Job != jobID {
				t.Fatal(err, ack)
			}
			m.Close()
			m = openTest(t, cfg)
			s.host = m
			again, err := s.Reserve(ctx, r)
			if err != nil || !proto.Equal(ack, again) {
				t.Fatal("lost idempotent response", again, err)
			}
			h := manifest{Origin: impostor, Key: pub, Generation: 1, Name: "demo.bin", Kind: "HTTP", Total: 456}
			if _, err := m.admit(h, nil, nil); err == nil {
				t.Fatal("accepted substituted origin")
			}
			switch scenario {
			case "expiry":
				entry := m.reservations[jobID]
				entry.Expires = time.Now().Add(-time.Second)
				m.reservations[jobID] = entry
				if err := statefile.Write(m.reservationPath(), m.reservations); err != nil {
					t.Fatal(err)
				}
				m.Close()
				m = openTest(t, cfg)
			case "revoke":
				editBook(t, m, dm.DestinationRequest{Action: "revoke", ID: d.ID, Senders: []string{origin}})
			case "complete":
				// A signed empty file can finish through the real receiver
				// and publication worker without a transport fixture.
				sum := sha256.Sum256(nil)
				h.Total, h.Digest = 0, sum[:]
			}
			if _, err := os.Stat(cfg.Folder); !os.IsNotExist(err) {
				t.Fatal("created inbox before manifest admission", err)
			}
			h.Origin = origin
			data, err := h.encode()
			if err != nil {
				t.Fatal(err)
			}
			j, err := m.admit(h, ed25519.Sign(key, data), nil)
			if err != nil {
				t.Fatal(err)
			}
			view := j.snapshot()
			switch scenario {
			case "success":
				// Admission starts a worker that can already have created
				// the private stage in the inbox by the time we inspect it.
				if view.Folder != testfs.RealDir(t, folder) || view.StagingFolder == "" ||
					view.Path != "" || view.State == dm.NeedsFolder || view.State == dm.Failed {
					t.Fatal(view)
				}
			case "complete":
				done := waitJob(t, m, j.id, finished)
				want := filepath.Join(testfs.RealDir(t, folder), h.Name)
				if done.Path != want || done.StagingFolder != "" {
					t.Fatal("published outside the reserved destination", done)
				}
				checkFile(t, want, nil)
			default:
				if view.State != dm.NeedsFolder || view.Folder != "" || view.Error == "" {
					t.Fatal("silent fallback", view)
				}
				if _, err = m.Action(t.Context(), dm.Request{Action: "resume", ID: j.id}); err != nil {
					t.Fatal(err)
				}
				waitJob(t, m, j.id, func(job dm.Job) bool { return job.State == dm.NeedsFolder })
			}
			if len(m.reservations) != 0 {
				t.Fatal("binding should live in job record after admission")
			}
			m.Close()
			if scenario == "expiry" || scenario == "revoke" {
				if _, err := os.Stat(cfg.Folder); !os.IsNotExist(err) {
					t.Fatal("created inbox for an invalid reservation", err)
				}
			} else if _, err := os.Stat(filepath.Join(cfg.Folder, h.Name)); !os.IsNotExist(err) {
				t.Fatal("published a reserved file in the default inbox", err)
			}
		})
	}
}

func TestOlderAndIndirectPeersCannotGrantOptions(t *testing.T) {
	m := openTest(t, testConfig(t))
	legacy := dm.Peer{ID: fingerprint([]byte("legacy")), Online: true, LastSeen: time.Now(), Mode: "automatic"}
	m.mu.Lock()
	m.links["legacy"] = &link{device: legacy}
	m.mu.Unlock()
	for _, id := range []string{legacy.ID, fingerprint([]byte("relayed"))} {
		if _, err := m.remoteDirectory(t.Context(), id); err == nil {
			t.Fatal("presented unverified options")
		}
	}
}
