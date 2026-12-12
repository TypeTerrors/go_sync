package status

import (
	"github.com/TypeTerrors/go_sync/internal/control"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	sm "github.com/TypeTerrors/go_sync/internal/sessionmodel"
	"github.com/TypeTerrors/go_sync/internal/telemetry"
	"testing"
	"time"
)

func TestPeerSummaryDoesNotRequirePermanentFolder(t *testing.T) {
	now := time.Now()
	host := control.Activity{PID: 42, Owner: "detached", Updated: now, Downloads: dm.Activity{Device: dm.Peer{ID: "host"}, Peers: []dm.Peer{{Name: "Studio", Online: true}, {Name: "Studio"}}, Active: 1, Mirroring: 2, Down: 55}}
	base := Model{Snapshot: telemetry.StatusSnapshot{PID: 101, Running: true}, Fresh: true, Peers: 8, KnownPeers: 11, Transfers: 2}
	actual := base.WithPeer(host, now)
	if actual.Peers != 1 || actual.KnownPeers != 2 || !actual.Managed || actual.Transfers != 1 || actual.Health != Syncing || actual.Rates.Receive != 55 || actual.Snapshot.PID != 42 {
		t.Fatalf("missing peer or duplicate transfers: %+v", actual)
	}
	host.Downloads.Attention = 1
	if m := (Model{}).WithPeer(host, now); m.Health != Warning || !m.Fresh {
		t.Fatal(m)
	}
	if m := (Model{}).WithPeer(host, now.Add(time.Minute)); m.Fresh || m.Peer != nil {
		t.Fatal("stale peer marked live")
	}
}

func TestDownloadActivityDespiteWaitingFolder(t *testing.T) {
	now := time.Now()
	p := control.Activity{PID: 20, Updated: now, Permanent: &sm.PermanentStatus{Configured: true, Running: true}}
	if got := (Model{}).WithPeer(p, now); got.Title != "Waiting for folder status" {
		t.Fatalf("freshly started folder looked paused: %+v", got)
	}
	m := Model{Fresh: true, Snapshot: telemetry.StatusSnapshot{PID: 20}, Title: "Waiting for peers", Health: Warning}
	p.Downloads.Peers = []dm.Peer{{Online: true}}
	if got := m.WithPeer(p, now); got.Title != "Folder sync waiting for peers" {
		t.Fatal(got)
	}
	p.Downloads.Active = 1
	if got := m.WithPeer(p, now); got.Title != "Transferring" || got.Health != Syncing {
		t.Fatal(got)
	}
	m.Health, m.Title = Error, "Scan error"
	if got := m.WithPeer(p, now); got.Health != Error || got.Title != "Scan error" {
		t.Fatal(got)
	}
}
