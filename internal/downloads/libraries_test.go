package downloads

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/testfs"
)

func TestServiceLibraries(t *testing.T) {
	cfg := testConfig(t)
	movies, tv := t.TempDir(), t.TempDir()
	a, b := fingerprint([]byte("Laptop")), fingerprint([]byte("Office"))
	cfg.Destinations = "Movies=" + movies + "\nTV Shows=" + tv + "\n"
	cfg.Origins = a + ", " + a
	m := openTest(t, cfg)
	book := editBook(t, m, dm.DestinationRequest{Action: "list"})
	if len(book.Entries) != 2 || book.Default.Path != cfg.Folder || book.Entries[1].Label != "TV Shows" {
		t.Fatal(book)
	}
	d := book.Entries[0]
	wantMovies := testfs.RealDir(t, movies)
	if !d.Managed || d.AllOrigins || !slices.Equal(d.Senders, []string{a}) || !d.Available || d.ShowPath || d.Path != wantMovies {
		t.Fatal(d)
	}
	if loc, err := m.allowed(a, d.ID, d.Revision); err != nil || loc.Folder != wantMovies {
		t.Fatal(loc, err)
	}
	if _, err := m.allowed(b, d.ID, d.Revision); err == nil {
		t.Fatal("unlisted origin")
	}
	for _, action := range []string{"allow", "remove", "display", "rename", "revoke"} {
		if _, err := m.Destinations(t.Context(), dm.DestinationRequest{Action: action, ID: d.ID, Label: "Rename", Senders: []string{b}}); err == nil {
			t.Fatal(action)
		}
	}
	private := t.TempDir()
	editBook(t, m, dm.DestinationRequest{Action: "add", Path: private, Label: "Private"})
	// Reordering and whitespace must not invalidate a remembered choice.
	m.Close()
	cfg.Destinations = "TV Shows=" + tv + "\n Movies = " + movies
	cfg.Origins = a
	m = openTest(t, cfg)
	if _, err := m.allowed(a, d.ID, d.Revision); err != nil {
		t.Fatal(err)
	}
	m.Close()
	cfg.Origins = "*"
	m = openTest(t, cfg)
	if _, err := m.allowed(a, d.ID, d.Revision); err == nil {
		t.Fatal("old approval survived changed policy")
	}
	book = editBook(t, m, dm.DestinationRequest{Action: "list"})
	now := book.Entries[2]
	if !now.Managed || !now.AllOrigins || len(now.Senders) != 0 || now.ID != d.ID || now.Revision == d.Revision {
		t.Fatal(now)
	}
	if _, err := m.allowed(b, now.ID, now.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err := m.allowed(b, book.Entries[0].ID, book.Entries[0].Revision); err == nil {
		t.Fatal("granted access to a private local destination")
	}
	m.Close()
	cfg.Origins, cfg.Destinations = "", ""
	cfg.Lifetime = peerprofile.NewLifetime(true, func() {})
	m = openTest(t, cfg)
	if err := m.StartService(); err != nil {
		t.Fatal(err)
	}
	if _, err := m.allowed(b, now.ID, now.Revision); err == nil {
		t.Fatal("launch without settings restored a stored grant")
	}
	m.Close()
	m = openTest(t, cfg)
	book = editBook(t, m, dm.DestinationRequest{Action: "list"})
	if len(book.Entries) != 1 || book.Entries[0].Path != testfs.RealDir(t, private) {
		t.Fatal(book)
	}
}

func TestServiceLibraryDirectoryIdentity(t *testing.T) {
	cfg := testConfig(t)
	movies := filepath.Join(t.TempDir(), "Movies")
	if err := os.Mkdir(movies, 0700); err != nil {
		t.Fatal(err)
	}
	cfg.Destinations = "Movies=" + movies
	cfg.Origins = "*"
	m := openTest(t, cfg)
	before := m.directory().Entries[0]
	m.Close()
	if err := os.Rename(movies, movies+".old"); err != nil {
		t.Fatal(err)
	}
	m = openTest(t, cfg)
	if m.directory().Entries[0].Available {
		t.Fatal("unmounted directory still available")
	}
	m.Close()
	if err := os.Mkdir(movies, 0700); err != nil {
		t.Fatal(err)
	}
	m = openTest(t, cfg)
	if m.directory().Entries[0].Available {
		t.Fatal("silently adopted a replacement directory")
	}
	if err := os.Remove(movies); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(movies+".old", movies); err != nil {
		t.Fatal(err)
	}
	after := m.directory().Entries[0]
	if !after.Available || before.ID != after.ID || before.Revision != after.Revision {
		t.Fatal(after)
	}
}

func TestServiceLibraryValidation(t *testing.T) {
	cfg := testConfig(t)
	valid := t.TempDir()
	line := "Movies=" + valid
	missing := filepath.Join(t.TempDir(), "missing")
	m := openTest(t, cfg)
	editBook(t, m, dm.DestinationRequest{Action: "add", Path: t.TempDir(), Label: "Local"})
	m.Close()
	state, err := os.ReadFile(m.policyPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ folders, access string }{
		{line, ""}, {"", "*"}, {line, "*," + cfg.Device.ID}, {line, "anyone"}, {line, cfg.Device.ID},
		{"Missing=relative", "*"}, {"Movies=../bad", "*"}, {"Movies", "*"}, {"=bad", "*"},
		{"Default inbox=" + valid, "*"}, {"local=" + valid, "*"}, {line + "\nmovies=" + t.TempDir(), "*"},
		{line + "\nSeries=" + valid, "*"}, {"Inbox=" + cfg.Folder, "*"}, {"Private=" + cfg.StateDir, "*"},
		{line + "\nTV Shows=" + missing, "*"},
	} {
		cfg.Destinations, cfg.Origins = tc.folders, tc.access
		if opened, err := Open(t.Context(), cfg); err == nil {
			opened.Close()
			t.Fatalf("accepted invalid settings %+v", tc)
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("created missing library")
	}
	if got, err := os.ReadFile(m.policyPath()); err != nil || !bytes.Equal(got, state) {
		t.Fatal("partially applied invalid settings", err)
	}
}
