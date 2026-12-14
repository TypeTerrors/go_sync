//go:build darwin || linux

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/cascade"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/statefile"
)

func TestWizardSavedDownloads(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "settings")
	solo, err := applySetup(t.Context(), dir, cascade.SetupPlan{Preset: cascade.Solo, Folder: "~/Local"}, false)
	if err != nil {
		t.Fatal(err)
	}
	opts := setupOptions(dir, true)
	for _, tc := range []struct{ trust, phrase, receive, launch string }{
		{cascade.NamedLAN, "only for this fixture", "", peerprofile.Interactive},
		{cascade.OpenLAN, "", "automatic", peerprofile.Service},
		{cascade.CreateGroup, "", "manual", peerprofile.Service},
	} {
		s, err := opts.Apply(t.Context(), cascade.SetupPlan{Preset: cascade.Cascade, Trust: tc.trust,
			Phrase: tc.phrase, Receive: tc.receive, Folder: "~/New"})
		if err != nil {
			t.Fatal(err)
		}
		if s.Saved == nil || s.Saved.Profile != s.Profile || s.Saved.Launch != tc.launch ||
			s.Saved.Receive != tc.receive || s.Saved.Preset != cascade.Cascade || s.Saved.ID == "" {
			t.Fatal("incorrect profile description", s.Saved)
		}
		if err := checkDownload(dir, *s.Saved); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(s.Profile, "state")); !os.IsNotExist(err) {
			t.Fatal("preview launched a peer")
		}
	}
	list, err := opts.Profiles()
	if err != nil || len(list) != 4 || list[0].Preset != cascade.Solo || !list[0].Default {
		t.Fatal("missing profiles", list, err)
	}
	b, _ := json.Marshal(list)
	if strings.Contains(string(b), "only for this fixture") || strings.Contains(string(b), "key") {
		t.Fatal("credential in chooser")
	}
	if got, err := peerprofile.Resolve(dir); err != nil || got != solo.Selection {
		t.Fatal("browsing changed the default", got, err)
	}
	if err := peerprofile.Save(dir, list[1].Selection); err != nil {
		t.Fatal(err)
	}
	again, err := opts.Profiles()
	if err != nil || len(again) != len(list) || !again[1].Default || again[0].Default {
		t.Fatal("pin hid the other profiles", again, err)
	}
}

func TestWizardCannotAdoptStaleOrRedirectedProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "settings")
	if _, err := applySetup(t.Context(), dir, cascade.SetupPlan{Preset: cascade.Solo, Folder: "~/Solo"}, false); err != nil {
		t.Fatal(err)
	}
	opts := setupOptions(dir, true)
	r, err := opts.Apply(t.Context(), cascade.SetupPlan{Preset: cascade.Cascade, Trust: cascade.NamedLAN,
		Phrase: "private setup fixture", Folder: "~/Private"})
	if err != nil {
		t.Fatal(err)
	}
	if err := statefile.Write(filepath.Join(r.Profile, "group", "lan.json"), lanSettings{Mode: "open"}); err != nil {
		t.Fatal(err)
	}
	if err := checkDownload(dir, *r.Saved); err == nil {
		t.Fatal("a stale private review allowed Open LAN")
	}
	outside := filepath.Join(home, "profile-8")
	if err := os.Rename(r.Profile, outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, r.Profile); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{outside, r.Profile} {
		if _, err := describeDownload(dir, path); err == nil {
			t.Fatal("accepted a redirected profile")
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "profile-9"), 0700); err != nil {
		t.Fatal(err)
	}
	list, err := opts.Profiles()
	if err != nil || len(list) != 1 || list[0].Preset != cascade.Solo {
		t.Fatal("exposed invalid or incomplete profile", list, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "selected-peer.json")); !os.IsNotExist(err) {
		t.Fatal("preview changed selection")
	}
}

func TestWizardRequiresTheReviewedHost(t *testing.T) {
	p := cascade.SavedProfile{Preset: cascade.Cascade, Trust: cascade.NamedLAN, ID: "test-device"}
	var host peerStatus
	host.Downloads.Device.ID = p.ID
	host.Discovery, host.LAN = true, "named"
	if err := checkSelectedHost(p, host); err != nil {
		t.Fatal(err)
	}
	for _, alter := range []func(*peerStatus){
		func(h *peerStatus) { h.LocalOnly = true },
		func(h *peerStatus) { h.Discovery = false },
		func(h *peerStatus) { h.Insecure = true },
		func(h *peerStatus) { h.Downloads.Device.ID = "other-device" },
		func(h *peerStatus) { h.LAN = "open" },
	} {
		wrong := host
		alter(&wrong)
		if err := checkSelectedHost(p, wrong); err == nil {
			t.Fatal("accepted a different host or sharing policy")
		}
	}
}
