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
