//go:build darwin || linux

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/cascade"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
)

func TestFreshLocalOnlyMatchesWizardWithoutLANMembership(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "cascade")
	// The desktop's "Use this computer only" starts a host with --local-only.
	// Inspect its persisted trust without opening a listener.
	for _, args := range [][]string{{"--local-only"}, nil} {
		o, err := parseDownloadOptions(append([]string{"host", "--profile", profile}, args...))
		if err != nil {
			t.Fatal(err)
		}
		if err := o.prepareNetwork(); err != nil {
			t.Fatal(err)
		}
		if !o.localOnly || !o.noMDNS || o.mode != "off" {
			t.Fatal("local-only policy was not retained")
		}
		if saved, err := o.profile.networkSettings(); err != nil || saved != nil || o.lan != nil {
			t.Fatalf("local-only host acquired automatic LAN membership: %v", err)
		}
		if err := o.saveOptions(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLocalOnlyRetainsExistingNamedMembership(t *testing.T) {
	p := downloadProfile(filepath.Join(t.TempDir(), "existing"))
	key := []byte("0123456789abcdef0123456789abcdef")
	if err := p.initialize("", &lanSettings{Mode: "named", Key: key}); err != nil {
		t.Fatal(err)
	}
	o, err := parseDownloadOptions([]string{"host", "--profile", string(p), "--local-only"})
	if err != nil {
		t.Fatal(err)
	}
	if err := o.prepareNetwork(); err != nil {
		t.Fatal(err)
	}
	saved, err := p.networkSettings()
	if err != nil || saved == nil || saved.Mode != "named" || string(saved.Key) != string(key) {
		t.Fatalf("existing membership changed: %v", err)
	}
	if !o.localOnly || !o.noMDNS || o.mode != "off" {
		t.Fatal("existing network overrode the requested local-only policy")
	}
}

func TestWizardFailClosed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "private")
	folder := filepath.Join(home, "keep")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(folder, "work")
	if err := os.WriteFile(file, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []cascade.SetupPlan{
		{Preset: cascade.Cascade, Folder: folder},
		{Preset: cascade.Cascade, Folder: folder, Trust: "unknown"},
		{Preset: cascade.Cascade, Folder: folder, Trust: cascade.OpenLAN, Receive: "unknown"},
		{Preset: cascade.Cascade, Folder: folder, Trust: cascade.OpenLAN, Phrase: "stale"},
		{Preset: cascade.Cascade, Folder: folder, Trust: cascade.OpenLAN, Identity: folder},
		{Preset: cascade.Cascade, Folder: folder, Trust: cascade.NamedLAN, Phrase: " "},
		{Preset: cascade.Cascade, Folder: folder, Trust: cascade.NamedLAN, Phrase: "test", Identity: folder},
		{Preset: cascade.Cascade, Folder: folder, Trust: cascade.CreateGroup, Phrase: "test"},
		{Preset: cascade.Cascade, Folder: folder, Trust: cascade.JoinGroup, Identity: folder},
		{Preset: cascade.Cascade, Folder: folder, Trust: cascade.JoinGroup, Identity: filepath.Join(home, "missing")},
		{Preset: cascade.Solo, Folder: folder, Trust: cascade.CreateGroup},
		{Preset: cascade.Solo, Folder: folder, Trust: cascade.OpenLAN},
		{Preset: cascade.Solo, Folder: dir},
		{Preset: cascade.Solo, Folder: file},
		{Preset: cascade.Solo, Folder: folder + "/../other"},
		{Preset: cascade.FolderSync, Folder: folder, Trust: cascade.JoinGroup, Identity: filepath.Join(home, "bundle"), FolderID: "work"},
		{Preset: cascade.FolderSync, Folder: folder, Trust: cascade.NamedLAN, FolderID: "work"},
		{Preset: cascade.FolderSync, Folder: folder, Trust: cascade.OpenLAN, FolderID: "work"},
		{Preset: cascade.FolderSync, Folder: home, Trust: cascade.CreateGroup, FolderID: "work"},
	} {
		if _, err := applySetup(t.Context(), dir, p, false); err == nil {
			t.Errorf("unsafe preset %s accepted", p.Preset)
		}
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "unchanged" {
		t.Fatal("existing data moved")
	}
	if got, err := hasProfile(dir); err != nil || got {
		t.Fatal("partial profile", err)
	}
	for _, args := range [][]string{{"--setup", "--job", "j"}, {"--setup", "--device", "d"}, {"--setup", "--network", "-"}, {"--setup", "--config", file}} {
		if _, err := parseDownloadOptions(args); err == nil {
			t.Fatal("conflicting flags accepted")
		}
	}
}

func TestWizardOpenLANProfileWithoutStartingHost(t *testing.T) {
	// Inspect only the files that the launcher would read. Do not start
	// discovery, bind sockets or attach to a service.
	for _, receive := range []string{"automatic", "", "manual"} {
		home := t.TempDir()
		t.Setenv("HOME", home)
		dir := filepath.Join(home, "config")
		result, err := applySetup(t.Context(), dir, cascade.SetupPlan{
			Preset: cascade.Cascade, Trust: cascade.OpenLAN, Receive: receive, Folder: "~/Inbox",
		}, false)
		if err != nil {
			t.Fatal(err)
		}
		current, err := peerprofile.Resolve(dir)
		if err != nil || current != result.Selection {
			t.Fatal("unexpected default", err)
		}
		p := downloadProfile(current.Profile)
		lan, err := p.networkSettings()
		if err != nil || lan == nil || lan.Mode != "open" || lan.Key != nil {
			t.Fatal("not a fresh Open LAN policy", err)
		}
		opts, err := p.savedOptions()
		if err != nil || opts["receive-mode"] != receive || opts["local-only"] != "" || opts["network"] != "" {
			t.Fatal("wrong receiving policy", receive, err)
		}
		for _, path := range []string{p.path("group", "authority", "ca-key.pem"), p.path("state")} {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("unexpected signing key or live state", err)
			}
		}
	}
}

func TestWizardIncompleteProfileCannotBecomePublic(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	r, err := applySetup(t.Context(), filepath.Join(home, "config"), cascade.SetupPlan{
		Preset: cascade.Cascade, Trust: cascade.NamedLAN, Phrase: "synthetic private group", Folder: "~/Incoming",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	p := downloadProfile(r.Profile)
	saved := filepath.Join(home, "saved-group")
	if err = os.Rename(p.path("group"), saved); err != nil {
		t.Fatal(err)
	}
	// Exercise the ordinary network preparation path, without starting a
	// host or any sockets. Also reject reissuing an unrelated invitation.
	host, err := parseDownloadOptions([]string{"host", "--profile", r.Profile})
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range []func() error{host.prepareNetwork, func() error { return p.init("") }} {
		if err = run(); err == nil || !strings.Contains(err.Error(), "missing its group") {
			t.Fatalf("incomplete profile accepted: %v", err)
		}
		if _, err = os.Stat(p.path("group")); !os.IsNotExist(err) || host.lan != nil {
			t.Fatal("unexpected replacement identity")
		}
	}
	if err = os.Rename(saved, p.path("group")); err != nil {
		t.Fatal(err)
	}
	if err = host.prepareNetwork(); err != nil || host.lan == nil {
		t.Fatalf("restoring the original group failed: %v", err)
	}
	if lan, err := p.networkSettings(); err != nil || lan == nil || lan.Mode != "named" {
		t.Fatal("private group lost", err)
	}
}

func TestWizardConcurrentSetupAndExistingDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "gs")
	draft := cascade.SetupPlan{Preset: cascade.Solo, Folder: "~/Local"}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Go(func() {
			_, err := applySetup(t.Context(), dir, draft, false)
			results <- err
		})
	}
	wg.Wait()
	a, b := <-results, <-results
	if (a == nil) == (b == nil) {
		t.Fatal("expected exactly one setup", a, b)
	}
	current, err := peerprofile.Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	profile := downloadProfile(current.Profile)
	before, err := profile.savedOptions()
	if err != nil || before["local-only"] != "true" || !strings.HasSuffix(before["folder"], "/Local") {
		t.Fatal(before, err)
	}
	if s, err := profile.networkSettings(); err != nil || s != nil {
		t.Fatal("Solo initialized a LAN")
	}
	if err := peerprofile.Save(dir, current); err != nil {
		t.Fatal(err)
	}
	phrase := "synthetic setup phrase"
	next, err := applySetup(t.Context(), dir, cascade.SetupPlan{Preset: cascade.Cascade, Folder: "~/New", Trust: cascade.NamedLAN, Phrase: phrase, Receive: "manual"}, true)
	if err != nil || next.Selection == current {
		t.Fatal("failed to create a separate profile", err)
	}
	same, err := peerprofile.Resolve(dir)
	if err != nil || same != current {
		t.Fatal("existing selection changed", err)
	}
	data, err := os.ReadFile(filepath.Join(next.Profile, "group", "lan.json"))
	var lan lanSettings
	if err != nil || json.Unmarshal(data, &lan) != nil || strings.Contains(string(data), phrase) || lan.Mode != "named" || len(lan.Key) != 32 {
		t.Fatal("unsafe LAN state", err)
	}
	opts, err := downloadProfile(next.Profile).savedOptions()
	if err != nil || opts["receive-mode"] != "manual" || opts["network"] != "" {
		t.Fatal("wrong receiving settings", err)
	}
}

func TestWizardRejectsRedirectedSlotAndUnavailableFolders(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "private")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	readonly := filepath.Join(home, "readonly")
	if err := os.Mkdir(readonly, 0500); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"/mnt/missing-gosync-wizard-volume/inbox", readonly} {
		if _, err := applySetup(t.Context(), dir, cascade.SetupPlan{Preset: cascade.Solo, Folder: folder}, false); err == nil {
			t.Fatal("unavailable folder accepted")
		}
	}
	if err := os.Symlink(dir, filepath.Join(dir, "cascade")); err != nil {
		t.Fatal(err)
	}
	if _, err := applySetup(t.Context(), dir, cascade.SetupPlan{Preset: cascade.Solo, Folder: "~/local"}, false); err == nil {
		t.Fatal("redirected slot accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "host-options.json")); !os.IsNotExist(err) {
		t.Fatal("wrote through a link")
	}
}
