//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/testfs"
)

func TestRequestMoveThroughSource(t *testing.T) {
	ca := authority(t)
	a := startNode(t, ca, "Atlas", "automatic")
	b := startNode(t, ca, "Studio", "automatic", a)
	c := startNode(t, ca, "Mini", "automatic", a, b)
	readyPeers(t, a, b, c)
	media := offerFolder(t, b, "Media", a.id, c.id)
	g := gatedSource(t)
	id := a.submit(t, g.URL)
	b.wait(t, id, func(j dm.Job) bool { return j.Device(b.id).Bytes >= dm.ChunkSize })
	c.wait(t, id, func(j dm.Job) bool { return j.Device(c.id).Bytes >= dm.ChunkSize })
	move := dm.Request{Action: "move", ID: id, Destinations: map[string]dm.Choice{b.id: choice(media)}}
	if _, err := c.Action(t.Context(), move); err == nil {
		t.Fatal("non-origin moved another receiver")
	}
	if _, err := a.Action(t.Context(), move); err != nil {
		t.Fatal(err)
	}
	if j := b.job(id); j.Folder != media.Path || j.StagingFolder != b.wantInbox || j.ReceiverChoice {
		t.Fatalf("not staging in the inbox: %+v", j)
	}
	if entries, err := os.ReadDir(media.Path); err != nil || len(entries) != 0 {
		t.Fatal("exposed a partial", err)
	}
	a.wait(t, id, func(j dm.Job) bool { return j.Device(b.id).Destination == "Media" })
	if raw, _ := json.Marshal(a.job(id)); bytes.Contains(raw, []byte(media.Path)) {
		t.Fatal("receiver path leaked")
	}
	// Asking for the receiver default is allowed at any time before publication.
	move.Destinations[b.id] = dm.Choice{}
	if _, err := a.Action(t.Context(), move); err != nil {
		t.Fatal(err)
	}
	if j := b.job(id); j.Folder != b.wantInbox || j.StagingFolder != "" {
		t.Fatal("failed to clear selection")
	}
	move.Destinations[b.id] = choice(media)
	if _, err := a.Action(t.Context(), move); err != nil {
		t.Fatal(err)
	}
	owner := t.TempDir()
	if _, err := c.Action(t.Context(), dm.Request{Action: "move", ID: id, Folder: owner}); err != nil {
		t.Fatal(err)
	}
	if !c.job(id).ReceiverChoice {
		t.Fatal("receiver choice not pinned")
	}
	other := offerFolder(t, c, "Elsewhere", a.id)
	if _, err := a.Action(t.Context(), dm.Request{Action: "move", ID: id, Destinations: map[string]dm.Choice{c.id: choice(other)}}); err == nil {
		t.Fatal("origin overrode owner")
	}
	g.release()
	a.check(t, id, g.data)
	for node, folder := range map[*downloadNode]string{b: media.Path, c: testfs.RealDir(t, owner)} {
		if j := node.check(t, id, g.data); filepath.Dir(j.Path) != folder {
			t.Fatal("wrong folder", j.Path)
		}
	}
	if _, err := a.Action(t.Context(), move); err == nil {
		t.Fatal("origin moved a finished copy")
	}
	if g.requests.Load() != 1 {
		t.Fatal("fetched again")
	}
}

func TestReceiverRecoversWhenFinalFolderDisappears(t *testing.T) {
	for _, scenario := range []string{"unplug", "permissions", "choose-another"} {
		t.Run(scenario, func(t *testing.T) {
			ca := authority(t)
			a := startNode(t, ca, "Atlas", "automatic")
			b := startNode(t, ca, "Studio", "automatic", a)
			c := startNode(t, ca, "Mini", "automatic", b)
			readyPeers(t, a, b)
			dest := offerFolder(t, b, "Archive", a.id)
			g := gatedSource(t)
			id, err := a.Action(t.Context(), dm.Request{Action: "add", Source: g.URL, Destinations: map[string]dm.Choice{b.id: choice(dest)}})
			if err != nil {
				t.Fatal(err)
			}
			c.wait(t, id, func(j dm.Job) bool { return j.Device(c.id).Bytes >= dm.ChunkSize })
			if scenario == "permissions" {
				if err = os.Chmod(dest.Path, 0500); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(dest.Path, 0700) })
			} else {
				if err = os.Rename(dest.Path, dest.Path+".away"); err != nil {
					t.Fatal(err)
				}
				if err = os.Mkdir(dest.Path, 0700); err != nil {
					t.Fatal(err)
				}
			}
			g.release()
			a.check(t, id, g.data)
			failed := b.wait(t, id, func(j dm.Job) bool { return j.State == dm.NeedsFolder })
			if failed.Device(b.id).Bytes != int64(len(g.data)) || failed.StagingFolder != b.wantInbox || failed.Path != "" || failed.Error == "" {
				t.Fatalf("unsafe state: %+v", failed)
			}
			a.wait(t, id, func(j dm.Job) bool { return j.Device(b.id).State == dm.NeedsFolder })
			c.check(t, id, g.data)
			if files, err := os.ReadDir(dest.Path); err != nil || len(files) != 0 {
				t.Fatal("wrote to wrong folder", err)
			}
			stages, _ := filepath.Glob(filepath.Join(b.cfg.ReceiveFolder, ".gosync-local-*"))
			if len(stages) != 1 {
				t.Fatal("missing protected stage", stages)
			}
			if data, err := os.ReadFile(stages[0]); err != nil || !bytes.Equal(data, g.data) {
				t.Fatal("lost verified bytes", err)
			}
			b.close()
			b.serve(t, "Studio")
			b.wait(t, id, func(j dm.Job) bool { return j.State == dm.NeedsFolder })
			retry := dm.Request{Action: "resume", ID: id}
			final := dest.Path
			switch scenario {
			case "unplug":
				if err = os.Remove(dest.Path); err != nil {
					t.Fatal(err)
				}
				if err = os.Rename(dest.Path+".away", dest.Path); err != nil {
					t.Fatal(err)
				}
			case "permissions":
				if err = os.Chmod(dest.Path, 0700); err != nil {
					t.Fatal(err)
				}
			case "choose-another":
				final = t.TempDir()
				retry.Action, retry.Folder = "move", final
			}
			if _, err = b.Action(t.Context(), retry); err != nil {
				t.Fatal(err)
			}
			if j := b.check(t, id, g.data); filepath.Dir(j.Path) != testfs.RealDir(t, final) {
				t.Fatal("unexpected fallback", j.Path)
			}
			if g.requests.Load() != 1 {
				t.Fatal("fetched again")
			}
		})
	}
}

func TestMoveCLI(t *testing.T) {
	peer := strings.Repeat("b", 32)
	named := peer + "=" + strings.Repeat("c", 32) + "@23"
	for _, input := range [][]string{{"--folder", "target", "--confirm"}, {"--destination", named}, {"--destination", peer + "=default"}} {
		o, err := parseDownloadOptions(append([]string{"move", "job"}, input...))
		if err != nil || o.arg != "job" || o.confirm != (o.folder != "") || o.folder == "" && len(o.routes) != 1 {
			t.Fatal(input, o, err)
		}
	}
	for _, input := range [][]string{nil, {"--confirm"}, {"--folder", "target", "--destination", named}, {"--destination", named, "--confirm"}, {"--destination", peer + "=/tmp"}, {"--destination", named, "--destination", strings.Repeat("a", 32) + "=default"}} {
		if _, err := parseDownloadOptions(append([]string{"move", "job"}, input...)); err == nil {
			t.Fatal("accepted", input)
		}
	}
}

func TestRememberedChoiceIsLocalAndRechecked(t *testing.T) {
	ca := authority(t)
	a := startNode(t, ca, "Atlas", "automatic")
	b := startNode(t, ca, "Studio", "automatic", a)
	readyPeers(t, a, b)
	media := offerFolder(t, b, "Media", a.id)
	save := dm.DestinationRequest{Action: "remember", Peer: b.id, ID: media.ID, Revision: media.Revision, Label: "forged"}
	got := a.book(t, save)
	if got.Preferences[b.id].Label != "Media" {
		t.Fatal("trusting sender label", got)
	}
	delete(got.Preferences, b.id)
	if len(b.Snapshot().Preferences) != 0 || len(a.Snapshot().Preferences) != 1 {
		t.Fatal("preference leaked or mutable")
	}
	a.close()
	a.serve(t, "Atlas")
	readyPeers(t, a, b)
	for _, override := range []bool{false, true} {
		g := gatedSource(t)
		req := dm.Request{Action: "add", Source: g.URL}
		want := media.Path
		if override {
			req.Destinations = map[string]dm.Choice{b.id: {}}
			want = b.wantInbox
		}
		id, err := a.Action(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		start := b.wait(t, id, func(j dm.Job) bool { return j.Device(b.id).Bytes >= dm.ChunkSize })
		if start.Folder != want || !override && start.StagingFolder != b.wantInbox {
			t.Fatalf("wrong routing: %+v", start)
		}
		g.release()
		a.check(t, id, g.data)
		if filepath.Dir(b.check(t, id, g.data).Path) != want || len(a.Snapshot().Preferences) != 1 {
			t.Fatal("wrong directory after use")
		}
	}
	b.book(t, dm.DestinationRequest{Action: "revoke", ID: media.ID, Senders: []string{a.id}})
	if _, err := a.Destinations(t.Context(), save); err == nil {
		t.Fatal("saved a revoked choice")
	}
	g := gatedSource(t)
	id := a.submit(t, g.URL)
	a.wait(t, id, func(j dm.Job) bool { return j.State == dm.NeedsDestination })
	if g.requests.Load() != 0 || b.job(id).ID != "" {
		t.Fatal("revoked choice fell back")
	}
	second, err := a.Action(t.Context(), dm.Request{Action: "reroute", ID: id})
	if err != nil {
		t.Fatal(err)
	}
	g.release()
	a.check(t, second, g.data)
	if filepath.Dir(b.check(t, second, g.data).Path) != b.wantInbox {
		t.Fatal("correction ignored")
	}
	b.close()
	a.close()
	a.serve(t, "Atlas")
	// With a saved but offline peer a solo download still starts.
	g = gatedSource(t)
	g.release()
	last := a.submit(t, g.URL)
	if len(a.check(t, last, g.data).Destinations) != 0 {
		t.Fatal("offline device blocked local download")
	}
	if p := a.book(t, dm.DestinationRequest{Action: "reset", Peer: b.id}); len(p.Preferences) != 0 {
		t.Fatal("failed to clear offline")
	}
	b.serve(t, "Studio")
	if filepath.Dir(b.check(t, last, g.data).Path) != b.wantInbox {
		t.Fatal("late join wrong folder")
	}
}
