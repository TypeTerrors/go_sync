package downloads

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/statefile"
	pb "github.com/TypeTerrors/go_sync/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// A valid signed empty transfer can run all the way through publication
// without needing a network or a fixture payload.
func signedDownload(t *testing.T, origin string) (record, ed25519.PrivateKey) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(nil)
	h := manifest{Key: pub, Origin: origin, Generation: 1, Name: "sample.bin", Kind: "HTTP", Digest: digest[:]}
	b, err := h.encode()
	if err != nil {
		t.Fatal(err)
	}
	return record{State: dm.Complete, FinalName: h.Name, Header: h, Signature: ed25519.Sign(key, b)}, key
}

func readPrior(t *testing.T, path string) PriorJobs {
	t.Helper()
	root, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	prior := make(PriorJobs)
	prior.Include(root)
	return prior
}

func TestPriorJobsRequirePublishedRecords(t *testing.T) {
	path := t.TempDir()
	dir := filepath.Join(path, "state", "downloads")
	origin := fingerprint([]byte("origin"))
	write := func(name string, value any) {
		t.Helper()
		if err := statefile.Write(filepath.Join(dir, name+".json"), value); err != nil {
			t.Fatal(err)
		}
	}
	expected := PriorJobs{}
	for _, state := range []string{dm.Queued, dm.Offered, dm.Running, dm.Failed, dm.Verifying,
		dm.NeedsFolder, dm.Canceled, dm.Paused, dm.Moving, dm.Complete} {
		r, _ := signedDownload(t, origin)
		r.State = state
		id := fingerprint(r.Header.Key)
		if state == dm.Complete {
			expected[id] = true
		}
		write(id, r)
	}
	for _, alter := range []func(*record){
		func(r *record) { r.Signature[0] ^= 1 },
		func(r *record) { r.Header.Digest = nil },
		func(r *record) { r.FinalName = "" },
		func(r *record) { r.FinalName = "../unpublished" },
		func(r *record) { r.Private = true },
	} {
		r, _ := signedDownload(t, origin)
		alter(&r)
		write(fingerprint(r.Header.Key), r)
	}
	moved, _ := signedDownload(t, origin)
	moved.State, moved.Move = dm.Moving, &moveIntent{Published: true}
	expected[fingerprint(moved.Header.Key)] = true
	write(fingerprint(moved.Header.Key), moved)
	write(fingerprint([]byte("mismatched ID")), moved)
	write(fingerprint([]byte("damaged")), "invalid record")
	forgotten := fingerprint([]byte("previously forgotten"))
	write("forgotten", map[string]bool{forgotten: true, "invalid": true, fingerprint([]byte("false")): false})
	expected[forgotten] = true
	if got := readPrior(t, path); !maps.Equal(got, expected) {
		t.Fatalf("prior jobs %v, want %v", got, expected)
	}
}

type replayClient struct{ pb.DownloadServiceClient }

func (replayClient) Describe(context.Context, *pb.DownloadRef, ...grpc.CallOption) (*pb.DownloadDescriptor, error) {
	return nil, errors.New("requested a descriptor for a completed job")
}

func TestPriorJobsSkipRemoteOffersWithoutClaimingCopies(t *testing.T) {
	ctx, origin := testSender(t, "origin")
	r, key := signedDownload(t, origin)
	id := fingerprint(r.Header.Key)
	path := t.TempDir()
	old := testConfig(t)
	old.StateDir = filepath.Join(path, "state", "downloads")
	m := openTest(t, old)
	if _, err := m.admit(r.Header, r.Signature, nil); err != nil {
		t.Fatal(err)
	}
	original := waitJob(t, m, id, finished).Path
	m.Close()
	cfg := testConfig(t)
	cfg.Folder = old.Folder
	cfg.PriorJobs = readPrior(t, path)
	m = openTest(t, cfg)
	// The origin and a relay can both offer a finished job on every poll.
	for _, sender := range []string{origin, fingerprint([]byte("relay"))} {
		offer := &pb.DownloadListing{Job: id, Generation: 1, Progress: []*pb.DownloadProgress{{Id: sender}}}
		if err := m.process(ctx, &link{client: replayClient{}}, offer); err != nil {
			t.Fatal(err)
		}
		if _, err := m.admit(r.Header, r.Signature, offer); err == nil {
			t.Fatal("accepted a duplicate during admission")
		}
	}
	d := editBook(t, m, dm.DestinationRequest{Action: "add", Path: t.TempDir(), Label: "Media", Senders: []string{origin}}).Entries[0]
	res := &pb.DownloadReservation{JobKey: r.Header.Key, Receiver: cfg.Device.ID, Destination: d.ID, Revision: d.Revision}
	res.Signature = ed25519.Sign(key, reservationProof(origin, res))
	s := service{host: m}
	if _, err := s.Reserve(ctx, res); status.Code(err) != codes.FailedPrecondition {
		t.Fatal("accepted a new destination for a previous copy", err)
	}
	if len(m.Snapshot().Jobs) != 0 || len(m.reservations) != 0 || len(m.forgotten) != 0 {
		t.Fatal("imported history or remote state into a different profile")
	}
	// A new job with identical name and bytes is a legitimate collision.
	next, _ := signedDownload(t, origin)
	j, err := m.admit(next.Header, next.Signature, nil)
	if err != nil {
		t.Fatal(err)
	}
	if file := waitJob(t, m, j.id, finished).Path; filepath.Base(file) != "sample (1).bin" {
		t.Fatal("new job did not keep both copies", file)
	}
	checkFile(t, original, nil)
	if err := m.forget(j); err != nil {
		t.Fatal(err)
	}
	if m.forgotten[id] {
		t.Fatal("earlier profile copied into local forget list")
	}
	if err := os.Remove(original); err != nil {
		t.Fatal(err)
	}
	if !readPrior(t, path)[id] {
		t.Fatal("local removal would trigger a fresh transfer")
	}
}

func TestPriorJobsPauseInterruptedReceiverUntilExplicitResume(t *testing.T) {
	cfg := testConfig(t)
	r, _ := signedDownload(t, fingerprint([]byte("origin")))
	id := fingerprint(r.Header.Key)
	r.State, r.FinalName, r.Folder = dm.Queued, "", cfg.Folder
	r.Assigned = location{Folder: r.Folder, Label: "Default inbox"}
	if err := statefile.Write(filepath.Join(cfg.StateDir, id+".json"), r); err != nil {
		t.Fatal(err)
	}
	cfg.PriorJobs = PriorJobs{id: true}
	cfg.Lifetime = peerprofile.NewLifetime(true, func() {})
	m := openTest(t, cfg)
	if m.lookup(id) != nil {
		t.Fatal("temporary sender reopened incoming work")
	}
	if err := m.StartService(); err != nil {
		t.Fatal(err)
	}
	j := m.lookup(id)
	if j == nil || j.snapshot().State != dm.Paused || j.snapshot().Error == "" {
		t.Fatal("a second transfer would auto-resume")
	}
	if _, err := os.Stat(cfg.Folder); !os.IsNotExist(err) {
		t.Fatal("created inbox before explicit resume", err)
	}
	if err := j.action(dm.Request{Action: "resume"}); err != nil {
		t.Fatal(err)
	}
	checkFile(t, waitJob(t, m, id, finished).Path, nil)
	m.Close()
	n := openTest(t, cfg)
	if current := n.lookup(id); current == nil || current.snapshot().State != dm.Complete {
		t.Fatal("local completion hidden after restart")
	}
}
