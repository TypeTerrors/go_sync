//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

func (n *downloadNode) book(t *testing.T, req dm.DestinationRequest) dm.DestinationBook {
	t.Helper()
	b, err := n.Destinations(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func offerFolder(t *testing.T, n *downloadNode, label string, senders ...string) dm.Destination {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Private collection", label)
	b := n.book(t, dm.DestinationRequest{Action: "add", Label: label, Path: dir, Senders: senders})
	return b.Entries[len(b.Entries)-1]
}

func choice(d dm.Destination) dm.Choice { return dm.Choice{ID: d.ID, Revision: d.Revision} }

func readyPeers(t *testing.T, peers ...*downloadNode) {
	t.Helper()
	for _, n := range peers {
		for end := time.Now().Add(10 * time.Second); ; {
			all := n.Snapshot().Peers
			if len(all) >= len(peers)-1 && !slices.ContainsFunc(all, func(p dm.Peer) bool { return !p.Online || !p.Destinations }) {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("destinations not negotiated on %s: %+v", n.id, all)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
}

type gated struct {
	URL      string
	data     []byte
	requests atomic.Int32
	release  func()
}

func gatedSource(t *testing.T) *gated {
	t.Helper()
	g := &gated{data: bytes.Repeat([]byte("recording"), 780003)}
	gate := make(chan struct{})
	g.release = sync.OnceFunc(func() { close(gate) })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.requests.Add(1)
		w.Header().Set("Content-Length", fmt.Sprint(len(g.data)))
		_, _ = w.Write(g.data[:3*dm.ChunkSize])
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
			return
		case <-gate:
		}
		_, _ = w.Write(g.data[3*dm.ChunkSize:])
	}))
	g.URL = srv.URL + "/recording.bin"
	t.Cleanup(srv.Close)
	t.Cleanup(g.release)
	return g
}

func TestMutualTLSApprovedFoldersAndConcurrentRelay(t *testing.T) {
	ca := authority(t)
	a := startWithFanout(t, ca, "Atlas", "automatic", 1)
	b := startWithFanout(t, ca, "Studio", "automatic", 1, a)
	c := startWithFanout(t, ca, "Mini", "automatic", 1, a, b)
	// With fanout one, the first receiver by certificate ID serves the
	// second. Pick the relay independently of the random test certificates.
	nodes := []*downloadNode{a, b, c}
	slices.SortFunc(nodes, func(l, r *downloadNode) int { return strings.Compare(l.id, r.id) })
	b, a, c = nodes[0], nodes[1], nodes[2]
	readyPeers(t, a, b, c)
	media := offerFolder(t, b, "Media", a.id, c.id)
	archive := offerFolder(t, c, "Archive", a.id)
	projects := offerFolder(t, a, "Projects", c.id)
	offerFolder(t, b, "For me only")
	menu := a.book(t, dm.DestinationRequest{Action: "list", Peer: b.id})
	raw, _ := json.Marshal(menu)
	if len(menu.Entries) != 1 || menu.Entries[0].ID != media.ID || len(menu.Entries[0].Senders) != 0 || menu.Default.Path != "" || strings.Contains(string(raw), "Private collection") || strings.Contains(string(raw), "For me only") || menu.Entries[0].Path != "" {
		t.Fatalf("leaked a private location %s", raw)
	}
	if bmenu := b.book(t, dm.DestinationRequest{Action: "list", Peer: c.id}); len(bmenu.Entries) != 0 {
		t.Fatal("unauthorized sender obtained a menu")
	}
	media = b.book(t, dm.DestinationRequest{Action: "display", ID: media.ID, ShowPath: true}).Entries[0]
	if d := c.book(t, dm.DestinationRequest{Action: "list", Peer: b.id}).Entries[0]; d.Path != "Media" || !d.Available {
		t.Fatal(d)
	}
	type transfer struct {
		origin, leaf *downloadNode
		dest         dm.Destination
		upstream     *gated
		id           string
	}
	jobs := []*transfer{{origin: a, leaf: c, dest: archive, upstream: gatedSource(t)}, {origin: c, leaf: a, dest: projects, upstream: gatedSource(t)}}
	for _, x := range jobs {
		r := dm.Request{Action: "add", Source: x.upstream.URL, Destinations: map[string]dm.Choice{b.id: choice(media), x.leaf.id: choice(x.dest)}}
		id, err := x.origin.Action(t.Context(), r)
		if err != nil {
			t.Fatal(err)
		}
		x.id = id
		// Changing an override must never silently turn all into a subset.
		r.Destinations = nil
		old, err := x.origin.Action(t.Context(), r)
		var existing dm.ExistingJob
		if !errors.As(err, &existing) || existing.ID != id || old != id {
			t.Fatalf("conflicting duplicate: %v, %s", err, old)
		}
	}
	for _, x := range jobs {
		pre := x.leaf.wait(t, x.id, func(j dm.Job) bool { return j.Device(x.leaf.id).Bytes >= 2*dm.ChunkSize })
		if pre.Device(x.leaf.id).Parent != b.id || pre.Folder != x.dest.Path || b.job(x.id).Folder != media.Path || pre.State == dm.Complete {
			t.Fatalf("expected relay before EOF: %+v", pre)
		}
		// Heartbeats are independent. The leaf can report first even
		// when all its verified chunks came from the relay.
		source := x.origin.wait(t, x.id, func(j dm.Job) bool {
			return j.Device(x.leaf.id).Bytes >= dm.ChunkSize && j.Device(b.id).Bytes >= dm.ChunkSize
		})
		if len(source.Targets) != 0 || source.Destinations[x.leaf.id].Label != x.dest.Label || source.Device(b.id).Destination != "Media" {
			t.Fatalf("incorrect published assignments: %+v", source)
		}
		relay := b.wait(t, x.id, func(j dm.Job) bool { return j.Device(x.leaf.id).Bytes >= dm.ChunkSize })
		if relay.Device(x.leaf.id).Destination != "" {
			t.Fatal("label reached a relay")
		}
		raw, _ := os.ReadFile(filepath.Join(x.origin.cfg.StateDir, "downloads", x.id+".json"))
		if bytes.Contains(raw, []byte("Private collection")) || !bytes.Contains(raw, []byte("Receipts")) {
			t.Fatal("origin lacks durable receipt or has receiver paths")
		}
	}
	late := startNode(t, ca, "Late", "automatic", b)
	for _, x := range jobs {
		late.wait(t, x.id, func(j dm.Job) bool { return j.Device(late.id).Bytes >= dm.ChunkSize })
		x.upstream.release()
		x.origin.check(t, x.id, x.upstream.data)
		for n, dir := range map[*downloadNode]string{b: media.Path, x.leaf: x.dest.Path, late: late.cfg.ReceiveFolder} {
			j := n.check(t, x.id, x.upstream.data)
			if filepath.Dir(j.Path) != dir {
				t.Fatal("wrong publication directory", j.Path)
			}
		}
		if x.upstream.requests.Load() != 1 {
			t.Fatalf("fetched %d times", x.upstream.requests.Load())
		}
	}
	if b.job(jobs[0].id).Path == b.job(jobs[1].id).Path {
		t.Fatal("collision overwrote a copy")
	}
}

func TestExplicitChoiceNeverFallsBack(t *testing.T) {
	ca := authority(t)
	a := startNode(t, ca, "Atlas", "automatic")
	b := startNode(t, ca, "Studio", "automatic", a)
	readyPeers(t, a, b)
	dest := offerFolder(t, b, "Projects", a.id)
	srv := gatedSource(t)
	req := dm.Request{Action: "add", Source: srv.URL, Destinations: map[string]dm.Choice{b.id: choice(dest)}}
	if err := os.Rename(dest.Path, dest.Path+".away"); err != nil {
		t.Fatal(err)
	}
	id, err := a.Action(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	blocked := func(j dm.Job) bool { return j.State == dm.NeedsDestination }
	a.wait(t, id, blocked)
	if b.job(id).ID != "" || srv.requests.Load() != 0 {
		t.Fatal("advertised or fetched before all reservations")
	}
	a.close()
	a.serve(t, "Atlas")
	a.wait(t, id, blocked)
	if err := os.Rename(dest.Path+".away", dest.Path); err != nil {
		t.Fatal(err)
	}
	readyPeers(t, a, b)
	if _, err = a.Action(t.Context(), dm.Request{Action: "resume", ID: id}); err != nil {
		t.Fatal(err)
	}
	b.wait(t, id, func(j dm.Job) bool { return j.Device(b.id).Bytes >= dm.ChunkSize })
	b.book(t, dm.DestinationRequest{Action: "rename", ID: dest.ID, Label: "New name"})
	srv.release()
	a.check(t, id, srv.data)
	if filepath.Dir(b.check(t, id, srv.data).Path) != dest.Path {
		t.Fatal("renamed label redirected active job")
	}
	b.book(t, dm.DestinationRequest{Action: "revoke", ID: dest.ID, Senders: []string{a.id}})
	second, err := a.Action(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	a.wait(t, second, blocked)
	if srv.requests.Load() != 1 || b.job(second).ID != "" {
		t.Fatal("used revoked access")
	}
	if entries, e := os.ReadDir(b.cfg.ReceiveFolder); e != nil || len(entries) != 0 {
		t.Fatal("unexpected fallback copy", e, entries)
	}
}

func TestOpaqueDestinationCLI(t *testing.T) {
	id := strings.Repeat("a", 32)
	location := strings.Repeat("b", 32)
	flags := []string{"add", "https://example.invalid/demo", "--destination", id + "=" + location + "@2"}
	o, err := parseDownloadOptions(flags)
	if err != nil || len(o.peers) != 0 || o.routes[id].ID != location || o.routes[id].Revision != 2 {
		t.Fatal("choice altered recipients", err)
	}
	for _, s := range []string{"/tmp", "name", id + "=/home/user", id + "=" + location, id + "=" + location + "@0", id + "=" + location + "@2"} {
		if _, err := parseDownloadOptions(append(flags, "--destination", s)); err == nil {
			t.Fatalf("accepted %q", s)
		}
	}
}
