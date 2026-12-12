package main

import (
	"strings"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/catalog"
	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

func TestTerminalStatusAndSearchKeepPrivateLinksOffscreen(t *testing.T) {
	s := peerStatus{Running: true, Profile: "/tmp/test"}
	s.PID, s.Owner = 1729, "detached"
	s.Downloads.Device = dm.Peer{Name: "Atlas", ID: strings.Repeat("a", 32), Mode: "automatic"}
	s.Downloads.Folder = "/tmp/files"
	s.Downloads.Jobs = []dm.ActivityJob{{Name: "Coast\nline", State: dm.Running, Bytes: 8 << 20}}
	out := peerSummary(s)
	for _, term := range []string{"Running", "1729", "automatic", "Atlas", "8 MiB", "Coast line", "permanent sync unconfigured"} {
		if !strings.Contains(out, term) {
			t.Fatalf("missing %s in %s", term, out)
		}
	}
	s.Running = false
	if out := peerSummary(s); !strings.Contains(out, "Stopped") || strings.Contains(out, "1729") {
		t.Fatal(out)
	}
	out = searchSummary([]catalog.Result{{Title: "Coastline", Provider: "Local", Size: 5 << 20, Link: "https://example.invalid/file?private", Seeds: -1}})
	if !strings.Contains(out, "Coastline") || strings.Contains(out, "private") || !strings.Contains(out, "5 MiB") {
		t.Fatal(out)
	}
	out = downloadSummary(dm.Snapshot{Device: s.Downloads.Device, Jobs: []dm.Job{{ID: "id", Name: "\x1b[0mHello", State: dm.Complete, Path: "/tmp/movie", Total: 0}}})
	if strings.Contains(out, "\x1b") || !strings.Contains(out, "/tmp/movie") || !strings.Contains(out, "complete") {
		t.Fatal(out)
	}
}

func TestJSONControlIsNeverAnInheritedHostFlag(t *testing.T) {
	for _, action := range []string{"background", "start", "status", "list", "search", "shutdown", "attach"} {
		o, err := parseDownloadOptions([]string{action, "--json"})
		if err != nil || !o.asJSON || len(o.hostFlags) != 0 {
			t.Fatalf("%s: %v  %+v", action, err, o)
		}
	}
}

func TestRoleAwareStatus(t *testing.T) {
	s := peerStatus{Running: true, Profile: "test"}
	s.Role, s.Terminals, s.LAN = "interactive", 2, "open"
	s.Downloads.Jobs = []dm.ActivityJob{{Name: "a", Delivery: dm.Delivery{Shared: true}}, {Name: "b", Delivery: dm.Delivery{Shared: true, Holders: []string{"NAS"}, Pending: 1}}}
	out := peerSummary(s)
	for _, part := range []string{"Send only", "2 terminals", "nearby services", "Service copy unconfirmed", "Verified on 1 service · 1 pending"} {
		if !strings.Contains(out, part) {
			t.Fatalf("missing %q in %s", part, out)
		}
	}
	s.Terminals = 1
	if !strings.Contains(peerSummary(s), "1 terminal  ·") {
		t.Fatal(peerSummary(s))
	}
	s.Running = false
	if !strings.Contains(peerSummary(s), "--mode=terminal") {
		t.Fatal(peerSummary(s))
	}
	s.ManuallyStopped = true
	if out := peerSummary(s); !strings.Contains(out, "--service") || strings.Contains(out, "--mode=terminal") {
		t.Fatal(out)
	}
	s.Config = "workspace.yaml"
	if out := peerSummary(s); !strings.Contains(out, "workspace") || strings.Contains(out, "--service") {
		t.Fatal(out)
	}
	jobs := downloadSummary(dm.Snapshot{Role: "interactive", LAN: "open", Peers: []dm.Peer{{Role: "interactive", Name: "Atlas", Mode: "off", Online: true}}})
	if strings.Count(jobs, "Send only") != 2 || strings.Contains(jobs, "send and receive") {
		t.Fatal(jobs)
	}
}
