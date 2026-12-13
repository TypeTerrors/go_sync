package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/statefile"
)

func TestNamedInterfaceSettings(t *testing.T) {
	p := downloadProfile(t.TempDir())
	path := p.path("host-options.json")
	for _, name := range []string{"", "missing-network-interface", "lo"} {
		if err := statefile.Write(path, map[string]string{"lan-interface": name}); err != nil {
			t.Fatal(err)
		}
		if _, err := parseDownloadOptions([]string{"host", "--profile", string(p)}); err == nil || !strings.Contains(err.Error(), "lan-interface") {
			t.Fatalf("accepted invalid saved selector %q: %v", name, err)
		}
	}
	if _, err := os.Stat(p.path("group")); !os.IsNotExist(err) {
		t.Fatal("parsing created a profile")
	}
}

func TestNamedInterfaceOptions(t *testing.T) {
	if os.Getenv("GOSYNC_PRIVATE_LAN") != "1" {
		t.Skip("use docs/demo/isolated.sh for the private mirror0 interface")
	}
	p := downloadProfile(t.TempDir())
	const flag = "--lan-interface=mirror0"
	for _, bad := range [][]string{
		{"background", flag, flag}, {"background", flag, "--local-only"},
		{"start", flag, "--no-mdns"}, {"start", flag, "--peers", "10.71.0.2:5000"},
		{"start", flag, "--invite-only"}, {"background", flag, "--state-dir", string(p)},
		{"desktop", flag, "--setup"}, {flag, "--config", "managed.json"},
	} {
		if _, err := parseDownloadOptions(bad); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	o, err := parseDownloadOptions([]string{"background", "--foreground", "--profile", string(p), flag})
	if err != nil {
		t.Fatal(err)
	}
	if err := o.prepareNetwork(); err == nil || !strings.Contains(err.Error(), "Named LAN") {
		t.Fatal("expected a private profile", err)
	}
	if _, err := os.Stat(p.path("group")); !os.IsNotExist(err) {
		t.Fatal("created group without a private network key")
	}
	o.networkKey = bytes.Repeat([]byte{31}, 32)
	if err := o.prepareNetwork(); err != nil {
		t.Fatal(err)
	}
	if err := o.saveOptions(); err != nil {
		t.Fatal(err)
	}
	saved, err := p.savedOptions()
	if err != nil || len(saved) != 1 || saved["lan-interface"] != "mirror0" {
		t.Fatal("expected to save the interface name alone", err)
	}
	restored, err := parseDownloadOptions([]string{"host", "--profile", string(p)})
	if err != nil || restored.link == nil || restored.link.Name() != "mirror0" {
		t.Fatal("failed to restore interface", err)
	}
	if err := restored.prepareNetwork(); err != nil || restored.lan.Mode() != "named" {
		t.Fatal("failed to restore private profile", err)
	}
	status := peerStatus{Running: true}
	status.LAN, status.LANAddress, status.LANInterface = "named", "10.71.0.1", "mirror0"
	if err := o.checkRunningNetwork(status); err != nil || !strings.Contains(peerSummary(status), "mirror0") {
		t.Fatal("missing status", err)
	}
	for _, v := range []*string{&status.LANAddress, &status.LANInterface, &status.LAN} {
		s := *v
		*v = ""
		if err := o.checkRunningNetwork(status); err == nil {
			t.Fatal("attached to an unscoped process")
		}
		*v = s
	}
	if err := os.Remove(p.path("group", "lan.json")); err != nil {
		t.Fatal(err)
	}
	if err := restored.prepareNetwork(); err == nil {
		t.Fatal("missing key permitted fallback")
	}
}
