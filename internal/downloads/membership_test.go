package downloads

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/TypeTerrors/go_sync/internal/autolan"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	pb "github.com/TypeTerrors/go_sync/proto"
)

func TestServiceRetentionBoundary(t *testing.T) {
	now := time.Date(2026, time.December, 12, 1, 0, 0, 0, time.UTC)
	entry := member{Token: "known", Seen: now}
	limit := 30 * 24 * time.Hour
	for _, age := range []time.Duration{-1, 0, limit - 1, limit, limit + 1} {
		if got := entry.current(now.Add(age)); got != (age >= 0 && age < limit) {
			t.Errorf("age %s: eligibility %v", age, got)
		}
	}
}

func TestOfflineServiceEligibility(t *testing.T) {
	const service = peerprofile.Service
	known := fingerprint([]byte("known"))
	late := fingerprint([]byte("new"))
	hello := &pb.DownloadHello{Role: service, ReceiveMode: "automatic", Name: "Same", Port: 9000}
	cfg := testConfig(t)
	cfg.LAN = &autolan.Network{}
	m := openTest(t, cfg)
	if err := m.observeService(known, hello); err != nil {
		t.Fatal(err)
	}
	h := manifest{Origin: cfg.Device.ID, LAN: &autolan.Origin{Mode: "open"}}
	access := m.catchUpSet(h)
	if access[known] == "" {
		t.Fatal("missing eligible service")
	}
	m.Close()
	m = openTest(t, cfg)
	if err := m.observeService(late, hello); err != nil {
		t.Fatal(err)
	}
	j := m.newJob(record{Header: h, Signature: []byte{1}, CatchUp: access, Created: time.Now().Add(-time.Hour), State: dm.Complete})
	if j.listing(late, nil, hello) != nil || j.listing(known, nil, nil) != nil {
		t.Fatal("new or unrecognized service granted past job")
	}
	if got := j.listing(known, nil, hello); got == nil || !got.Archive || !j.rec.participant(known) {
		t.Fatal("missing service catch-up")
	}
	j.rec.OpenPeers = nil
	j.rec.Archive = true
	j.rec.State = dm.Running
	j.rec.Created = time.Now()
	if j.listing(late, nil, hello) != nil {
		t.Fatal("a recovering relay reopened archive access")
	}
	h.Targets = []string{late}
	if len(m.catchUpSet(h)) != 0 {
		t.Fatal("expanded signed target list")
	}
	j.rec.Header = h
	if j.listing(known, nil, hello) != nil {
		t.Fatal("offered restricted job")
	}
}

func TestRosterExpiryAndRevocation(t *testing.T) {
	cfg := testConfig(t)
	cfg.LAN = &autolan.Network{}
	m := openTest(t, cfg)
	id := fingerprint([]byte("known"))
	see := func(role, mode string) {
		t.Helper()
		if err := m.observeService(id, &pb.DownloadHello{Role: role, ReceiveMode: mode}); err != nil {
			t.Fatal(err)
		}
	}
	for _, role := range []string{"", peerprofile.Interactive, peerprofile.Service} {
		see(peerprofile.Service, "manual")
		j := m.newJob(record{CatchUp: m.catchUpSet(manifest{})})
		if !j.canCatchUp(id) {
			t.Fatal("approval service not remembered")
		}
		see(role, "off")
		if j.canCatchUp(id) {
			t.Fatal("retained participant after change")
		}
		see(peerprofile.Service, "automatic")
		if j.canCatchUp(id) {
			t.Fatal("reactivated previous membership")
		}
	}
	j := m.newJob(record{CatchUp: m.catchUpSet(manifest{})})
	old := m.roster.state.Members[id]
	old.Seen = time.Now().Add(-serviceRetention)
	m.roster.state.Members[id] = old
	if j.canCatchUp(id) {
		t.Fatal("expired member")
	}
	see(peerprofile.Service, "automatic")
	if j.canCatchUp(id) {
		t.Fatal("old eligibility after expiry")
	}
	for i := 0; i < maxMembers+5; i++ {
		id = fmt.Sprintf("%032x", i)
		see(peerprofile.Service, "automatic")
	}
	if n := len(m.catchUpSet(manifest{})); n != maxMembers {
		t.Fatalf("unbounded roster %d", n)
	}
	m.Close()
	cfg.Device.ID = fingerprint([]byte("different owner"))
	if len(openTest(t, cfg).catchUpSet(manifest{})) > 0 {
		t.Fatal("roster crossed identities")
	}
}

func TestInteractiveNeverCarriesServiceRoster(t *testing.T) {
	cfg := testConfig(t)
	cfg.LAN = &autolan.Network{}
	cfg.Lifetime = peerprofile.NewLifetime(true, func() {})
	m := openTest(t, cfg)
	if err := m.observeService(fingerprint([]byte("receiver")), &pb.DownloadHello{Role: peerprofile.Service, ReceiveMode: "automatic"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(m.rosterPath()); !os.IsNotExist(err) {
		t.Fatal("temporary peer saved a roster")
	}
	if len(m.catchUpSet(manifest{})) != 0 {
		t.Fatal("temporary peer used a roster")
	}
	if validHello(&pb.DownloadHello{Role: peerprofile.Interactive, ReceiveMode: "automatic", Port: 1, Name: "ambiguous"}) {
		t.Fatal("interactive receiver")
	}
	if !validHello(&pb.DownloadHello{ReceiveMode: "automatic", Port: 1, Name: "legacy"}) {
		t.Fatal("legacy peer refused")
	}
}
