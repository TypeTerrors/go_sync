package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func TestSearchSFWIsAnOptionalPerQueryOverride(t *testing.T) {
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "q=coast" {
			t.Error("unexpected request", r.URL)
		}
		fmt.Fprint(w, `<rss><channel>
			<item><title>Coast</title><enclosure url="https://example.test/1"/></item>
			<item><title>Coast NSFW</title><enclosure url="https://example.test/2"/></item>
		</channel></rss>`)
	}))
	defer feed.Close()
	dir := t.TempDir()
	cfg, err := catalog.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	disabled := map[string]bool{}
	for _, p := range cfg.Providers {
		disabled[p.Name] = true
	}
	index := fmt.Sprintf(`{"indexers":[{"name":"Test","url":"%s?q={query}"}]}`, feed.URL)
	if err := os.WriteFile(filepath.Join(dir, "indexers.json"), []byte(index), 0600); err != nil {
		t.Fatal(err)
	}
	check := func(want int, flags ...string) {
		t.Helper()
		args := append([]string{"search", "coast", "--json", "--profile", dir}, flags...)
		o, err := parseDownloadOptions(args)
		if err != nil || len(o.hostFlags) != 0 {
			t.Fatal(args, err)
		}
		out, err := os.CreateTemp(dir, "json")
		if err != nil {
			t.Fatal(err)
		}
		original := os.Stdout
		os.Stdout = out
		defer func() { os.Stdout = original; out.Close() }()
		if err = o.execute(t.Context()); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(out.Name())
		var rows []catalog.Result
		if err != nil || json.Unmarshal(raw, &rows) != nil || len(rows) != want || rows[0].Title != "Coast" {
			t.Fatalf("search %v returned %s (%v)", flags, raw, err)
		}
	}
	for _, sfw := range []bool{false, true} {
		if err := cfg.Apply(disabled, sfw); err != nil {
			t.Fatal(err)
		}
		check(1, "--sfw")
		check(2, "--sfw=false")
		if sfw {
			check(1)
		} else {
			check(2)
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
