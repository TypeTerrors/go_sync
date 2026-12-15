//go:build darwin || linux

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/autolan"
	"github.com/TypeTerrors/go_sync/internal/cascade"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
)

func TestYOLOSetupAndStartup(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "profiles")
	password := "synthetic password for the fixture"
	plan := cascade.SetupPlan{Preset: cascade.Cascade, Trust: cascade.YOLO, Receive: "automatic",
		Phrase: password, Folder: filepath.Join(home, "Downloads")}
	created, err := applySetup(t.Context(), dir, plan, false)
	if err != nil {
		t.Fatal(err)
	}
	p := downloadProfile(created.Profile)
	saved, err := p.networkSettings()
	if err != nil || saved.Mode != autolan.YOLO || len(saved.Key) != 32 {
		t.Fatal("missing protected YOLO membership", err)
	}
	for _, name := range []string{"group/lan.json", "host-options.json"} {
		data, err := os.ReadFile(p.path(name))
		if err != nil || bytes.Contains(data, []byte(password)) {
			t.Fatal("missing file or exposed password", err)
		}
	}
	describe, err := describeDownload(dir, string(p))
	if err != nil || describe.Trust != cascade.YOLO || describe.Receive != "automatic" || describe.Launch != peerprofile.Service {
		t.Fatal("wrong saved role", err)
	}
	other, err := derivePasswordKey(password, false)
	if err != nil || bytes.Equal(saved.Key, other) {
		t.Fatal("named and YOLO groups reused a key")
	}
	fresh := func() downloadOptions {
		o, err := parseDownloadOptions([]string{"host", "--profile", string(p)})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	o := fresh()
	if err := o.prepareNetwork(); err != nil || o.lan.Mode() != autolan.YOLO || !o.yolo {
		t.Fatal("restart failed to retain YOLO", err)
	}
	// Neither a new password nor another transport with identical key bytes
	// may silently take over a saved peer.
	for _, yolo := range []bool{true, false} {
		o := fresh()
		o.yolo = yolo
		o.networkKey = saved.Key
		if yolo {
			o.networkKey = other
		}
		if o.checkSavedNetwork() == nil || o.prepareNetwork() == nil {
			t.Fatal("accepted a different network")
		}
	}
	regular := downloadProfile(filepath.Join(home, "ordinary"))
	if err := regular.initialize("", &lanSettings{Mode: "named", Key: saved.Key}); err != nil {
		t.Fatal(err)
	}
	o = downloadOptions{profile: regular, networkKey: saved.Key, yolo: true}
	if o.prepareNetwork() == nil {
		t.Fatal("upgraded an ordinary profile")
	}
}

func TestYOLORequiresAnExplicitPassword(t *testing.T) {
	for _, secret := range []string{"", "  ", "\n", "test\x00x", "a\rb", strings.Repeat("x", 1025)} {
		if key, err := derivePasswordKey(secret, true); err == nil || key != nil {
			t.Fatal("accepted invalid password")
		}
	}
	for _, args := range [][]string{
		{"--peer-settings", ""}, {"--peer-settings", "short"},
		{"--peer-settings", strings.Repeat("a", 32), "--job", "job"},
		{"--peer-settings", strings.Repeat("a", 32), "--yolo"},
		{"--setup", "--yolo"}, {"--yolo", "--network", "phrase"},
		{"--yolo=false"}, {"--yolo=fixture-secret"}, {"--yolo", "fixture-secret"},
		{"host", "--yolo", "--no-mdns"}, {"background", "--yolo", "--invite-only"},
		{"background", "--yolo", "--peers", "127.0.0.1:1234"}, {"start", "--yolo", "--local-only"},
	} {
		if _, err := parseDownloadOptions(args); err == nil || strings.Contains(err.Error(), "fixture-secret") {
			t.Fatal("ambiguous launch or password echoed in error")
		}
	}
	for _, mode := range []string{"off", "invalid"} {
		plan := cascade.SetupPlan{Preset: cascade.Cascade, Trust: cascade.YOLO, Receive: mode, Phrase: "unused"}
		if _, err := setupTrust(plan, ""); err == nil {
			t.Fatal("invalid wizard role")
		}
	}
	p := downloadProfile(filepath.Join(t.TempDir(), "uninitialized"))
	o := downloadOptions{profile: p, yolo: true}
	if o.prepareNetwork() == nil {
		t.Fatal("missing key")
	}
	if _, err := os.Stat(string(p)); !os.IsNotExist(err) {
		t.Fatal("missing password created a profile")
	}
}

func TestYOLOSendOnlyIsATerminalPolicy(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "profiles")
	for _, mode := range []string{"", "manual", "automatic"} {
		p := cascade.SetupPlan{Preset: cascade.Cascade, Trust: cascade.YOLO, Receive: mode,
			Phrase: "synthetic test password", Folder: "~/Downloads"}
		s, err := setupOptions(dir, true).Apply(t.Context(), p)
		if err != nil {
			t.Fatal(err)
		}
		if s.Saved.Receive != mode || (s.Saved.Launch == peerprofile.Interactive) != (mode == "") {
			t.Fatal("wrong saved role", s.Saved)
		}
		if mode != "" {
			continue
		}
		for range 2 {
			opts, err := parseDownloadOptions([]string{"host", "--profile", s.Profile})
			if err != nil || !opts.sendOnly || opts.mode != "off" {
				t.Fatal("sender reopened with receiving enabled", err)
			}
			if err := opts.prepareNetwork(); !errors.Is(err, errSendOnly) {
				t.Fatal("persistent launch accepted", err)
			}
			opts.temporary = true
			if err := opts.prepareNetwork(); err != nil || !opts.yolo || opts.lan.Mode() != autolan.YOLO {
				t.Fatal("failed to start sender", err)
			}
			if err = opts.saveOptions(); err != nil {
				t.Fatal(err)
			}
			if err = checkDownload(dir, *s.Saved); err != nil {
				t.Fatal("relaunch changed selected role", err)
			}
		}
		if _, err = parseDownloadOptions([]string{"host", "--profile", s.Profile, "--receive-mode", "automatic"}); !errors.Is(err, errSendOnly) {
			t.Fatal("receiver override ignored sender policy", err)
		}
		if err = (&hostController{sendOnly: true}).StartService(); !errors.Is(err, errSendOnly) {
			t.Fatal("implicit promotion of a sender", err)
		}
		if err = os.Remove(filepath.Join(s.Profile, "group", "lan.json")); err != nil {
			t.Fatal(err)
		}
		opts, err := parseDownloadOptions([]string{"host", "--profile", s.Profile})
		if err != nil {
			t.Fatal(err)
		}
		opts.temporary = true
		if !errors.Is(opts.prepareNetwork(), errSendOnly) || opts.lan != nil {
			t.Fatal("broken YOLO sender started sharing")
		}
	}
}

func TestPeerSettingsLinkNeverStartsAReceiver(t *testing.T) {
	p := filepath.Join(t.TempDir(), "stopped")
	o, err := parseDownloadOptions([]string{"--profile", p, "--peer-settings", strings.Repeat("a", 32)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.attach(t.Context()); err == nil || !strings.Contains(err.Error(), "no peer is running") {
		t.Fatal("stale Activity link did not fail closed", err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("stale Activity link created a new profile")
	}
}

func TestYOLODetachedLauncherCannotFallBack(t *testing.T) {
	old := os.Stdin
	t.Cleanup(func() { os.Stdin = old })
	t.Setenv("GOSYNC_LAN_KEY_STDIN", "yolo")
	for _, n := range []int{0, 31, 32} {
		p := downloadProfile(filepath.Join(t.TempDir(), "peer"))
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		os.Stdin = r
		if _, err = w.Write(bytes.Repeat([]byte{7}, n)); err != nil {
			t.Fatal(err)
		}
		w.Close()
		o := downloadOptions{profile: p, owner: "detached"}
		err = o.prepareNetwork()
		r.Close()
		if n == 32 {
			if err != nil || o.lan.Mode() != autolan.YOLO {
				t.Fatal("wrong mode from launcher", err)
			}
		} else if err == nil || o.lan != nil {
			t.Fatal("incomplete password proof fell back to sharing")
		}
	}
}
