package downloads

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/testfs"
)

func editBook(t *testing.T, m *Manager, req dm.DestinationRequest) dm.DestinationBook {
	t.Helper()
	b, err := m.Destinations(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDestinationSettingsSurviveRestart(t *testing.T) {
	cfg := testConfig(t)
	m := openTest(t, cfg)
	first := t.TempDir()
	second := t.TempDir()
	media := t.TempDir()
	origin := fingerprint([]byte("origin"))
	newInbox := func(path string) { editBook(t, m, dm.DestinationRequest{Action: "default", Path: path}) }
	newInbox(first)
	b := editBook(t, m, dm.DestinationRequest{Action: "add", Label: "Media", Path: media})
	d := b.Entries[0]
	if d.Path != testfs.RealDir(t, media) || !validID(d.ID) || !d.Available || d.Revision == 0 || d.ShowPath || len(d.Senders) != 0 {
		t.Fatal(d)
	}
	b = editBook(t, m, dm.DestinationRequest{Action: "allow", ID: d.ID, Senders: []string{origin, origin}})
	if !slices.Equal(b.Entries[0].Senders, []string{origin}) || b.Entries[0].Revision == d.Revision {
		t.Fatal("grant not recorded exactly once")
	}
	b.Entries[0].Senders[0] = "changed"
	if m.current().Entries[0].Senders[0] != origin {
		t.Fatal("caller mutated permissions")
	}
	if _, err := m.Destinations(t.Context(), dm.DestinationRequest{Action: "remove", ID: d.ID, Revision: d.Revision}); err == nil {
		t.Fatal("stale edit")
	}
	editBook(t, m, dm.DestinationRequest{Action: "rename", ID: d.ID, Label: "Films"})
	editBook(t, m, dm.DestinationRequest{Action: "display", ID: d.ID, ShowPath: true})
	editBook(t, m, dm.DestinationRequest{Action: "mode", Mode: "manual"})
	src := filepath.Join(t.TempDir(), "sample")
	data := []byte("save me")
	if err := os.WriteFile(src, data, 0600); err != nil {
		t.Fatal(err)
	}
	id := addTest(t, m, src)
	newInbox(second)
	if j := waitJob(t, m, id, finished); j.Path != filepath.Join(testfs.RealDir(t, first), "sample") {
		t.Fatal(j)
	}
	m.Close()
	m = openTest(t, cfg)
	b = editBook(t, m, dm.DestinationRequest{Action: "list"})
	if b.Default.Path != testfs.RealDir(t, second) || m.Activity().Device.Mode != "manual" || b.Device.Mode != "manual" || m.hello().ReceiveMode != "manual" || len(b.Entries) != 1 || b.Entries[0].ID != d.ID || b.Entries[0].Label != "Films" || !b.Entries[0].ShowPath || !slices.Equal(b.Entries[0].Senders, []string{origin}) {
		t.Fatal(b)
	}
	st, err := os.Stat(m.policyPath())
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatal("policy permissions", err)
	}
	if j := waitJob(t, m, addTest(t, m, src), finished); j.Path != filepath.Join(testfs.RealDir(t, second), "sample") {
		t.Fatal(j)
	}
	b = editBook(t, m, dm.DestinationRequest{Action: "revoke", ID: d.ID, Senders: []string{origin}})
	if len(b.Entries[0].Senders) > 0 {
		t.Fatal(b)
	}
	userFile := filepath.Join(media, "keep")
	if err := os.WriteFile(userFile, data, 0600); err != nil {
		t.Fatal(err)
	}
	b = editBook(t, m, dm.DestinationRequest{Action: "remove", ID: d.ID})
	if len(b.Entries) != 0 {
		t.Fatal(b)
	}
	checkFile(t, userFile, data)
	m.Close()
	cfg.ResetMode = true
	cfg.ResetFolder = true
	m = openTest(t, cfg)
	if m.device().Mode != "automatic" || m.current().Inbox.Folder != cfg.Folder {
		t.Fatal("explicit startup settings ignored")
	}
}

func TestDestinationBoundaries(t *testing.T) {
	cfg := testConfig(t)
	parent := t.TempDir()
	cfg.Reserved = []string{filepath.Join(parent, "sync")}
	m := openTest(t, cfg)
	valid := t.TempDir()
	blocked := t.TempDir()
	if err := os.Chmod(blocked, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(blocked, 0700) })
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(valid, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", "relative", "/", cfg.StateDir, filepath.Dir(cfg.StateDir), cfg.Reserved[0], filepath.Join(cfg.Reserved[0], "child"), parent, valid + "/../else", link, filepath.Join(link, "child"), "/etc/never", blocked} {
		if _, err := m.Destinations(t.Context(), dm.DestinationRequest{Action: "default", Path: path}); err == nil {
			t.Errorf("accepted path %q", path)
		}
	}
	if _, err := m.bind(location{Folder: valid}, false, math.MaxInt64); !storageError(err) {
		t.Fatal("capacity check", err)
	}
	editBook(t, m, dm.DestinationRequest{Action: "add", Label: "Files", Path: valid})
	for _, req := range []dm.DestinationRequest{
		{Action: "add", Label: "files", Path: t.TempDir()},
		{Action: "add", Label: "Default inbox", Path: t.TempDir()},
		{Action: "add", Label: "Nested", Path: filepath.Join(valid, "more")},
		{Action: "add", Label: "Bad\nlabel", Path: t.TempDir()},
		{Action: "add", Label: strings.Repeat("x", 41), Path: t.TempDir()},
		{Action: "add", Label: "Bad", Path: t.TempDir(), Senders: []string{"bad"}},
		{Action: "mode", Mode: "invalid"},
		{Action: "default", Peer: cfg.Device.ID, Path: t.TempDir()},
	} {
		if _, err := m.Destinations(t.Context(), req); err == nil {
			t.Fatalf("accepted %#v", req)
		}
	}
}

func TestMissingInboxNeverWritesToReplacement(t *testing.T) {
	m := openTest(t, testConfig(t))
	dir := t.TempDir()
	editBook(t, m, dm.DestinationRequest{Action: "default", Path: dir})
	unplugged := dir + "-offline"
	if err := os.Rename(dir, unplugged); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Rename(unplugged, dir) })
	src := filepath.Join(t.TempDir(), "same.txt")
	if err := os.WriteFile(src, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	id := addTest(t, m, src)
	blocked := func(j dm.Job) bool { return j.State == dm.NeedsFolder }
	waitJob(t, m, id, blocked)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("recreated missing mount")
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Action(t.Context(), dm.Request{Action: "resume", ID: id}); err != nil {
		t.Fatal(err)
	}
	waitJob(t, m, id, blocked)
	if err := os.Remove(dir); err != nil {
		t.Fatal("wrote to replacement", err)
	}
	if err := os.Rename(unplugged, dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "same.txt"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Action(t.Context(), dm.Request{Action: "resume", ID: id}); err != nil {
		t.Fatal(err)
	}
	got := waitJob(t, m, id, finished)
	if filepath.Base(got.Path) != "same (1).txt" {
		t.Fatal(got.Path)
	}
	checkFile(t, got.Path, []byte("new"))
	checkFile(t, filepath.Join(dir, "same.txt"), []byte("old"))
}

func TestStageRejectsReplacementLinks(t *testing.T) {
	m := openTest(t, testConfig(t))
	root := t.TempDir()
	original := filepath.Join(root, "source")
	safe := []byte("untouched")
	if err := os.WriteFile(original, safe, 0600); err != nil {
		t.Fatal(err)
	}
	loc, err := m.bind(location{Folder: root}, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	p := newPayload(root, ".gosync-local-stage", "", nil)
	p.volume = loc.Volume
	for _, link := range []func(string, string) error{os.Symlink, os.Link} {
		if err := link(original, filepath.Join(root, p.base)); err != nil {
			t.Fatal(err)
		}
		if err := p.prepare(); err == nil {
			t.Error("accepted link")
		}
		if err := p.writeAt([]byte("bad"), 0, true); !errors.Is(err, errFolder) {
			t.Error("wrote to link", err)
		}
		checkFile(t, original, safe)
		if err := os.Remove(filepath.Join(root, p.base)); err != nil {
			t.Fatal(err)
		}
	}
}
