package main

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPersistentConfigAndExplicitOverrides(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "config.json")
	if err := os.WriteFile(config, []byte(`{"sync-folder":"files","sync-interval":"250ms","fanout":2,"no-mdns":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	flags := flag.NewFlagSet("test", flag.ContinueOnError)
	folder := flags.String("sync-folder", "", "")
	interval := flags.Duration("sync-interval", time.Second, "")
	fanout := flags.Int("fanout", 0, "")
	noMDNS := flags.Bool("no-mdns", false, "")
	flags.String("config", "", "")
	if err := parseConfigFlags(flags, []string{"--config", config, "--fanout=3"}); err != nil {
		t.Fatal(err)
	}
	if *folder != filepath.Join(dir, "files") || *interval != 250*time.Millisecond || *fanout != 3 || !*noMDNS {
		t.Fatal("config/override not applied")
	}
	if err := os.WriteFile(config, []byte(`{"typo":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := parseConfigFlags(flags, []string{"--config", config}); err == nil {
		t.Fatal("unknown config key accepted")
	}
}

func TestIncomingFolderConfigAndCLIOverride(t *testing.T) {
	dir := t.TempDir()
	for _, ext := range []string{"json", "yaml"} {
		config := filepath.Join(dir, "receive."+ext)
		data := `{"receive-folder":"incoming","receive-mode":"off"}`
		if ext == "yaml" {
			data = "receive-folder: incoming\nreceive-mode: off\n"
		}
		if err := os.WriteFile(config, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		flags := flag.NewFlagSet("receive", flag.ContinueOnError)
		flags.String("config", "", "")
		folder := flags.String("receive-folder", "", "")
		mode := flags.String("receive-mode", "automatic", "")
		if err := parseConfigFlags(flags, []string{"--config", config, "--receive-mode", "manual"}); err != nil {
			t.Fatal(err)
		}
		if *folder != filepath.Join(dir, "incoming") || *mode != "manual" {
			t.Fatalf("%s: relative inbox or override lost: %q %q", ext, *folder, *mode)
		}
		chosen := filepath.Join(dir, "explicit")
		if err := parseConfigFlags(flags, []string{"--config", config, "--receive-folder", chosen}); err != nil {
			t.Fatal(err)
		}
		if *folder != chosen || *mode != "off" {
			t.Fatalf("%s: folder override changed explicit mode: %q %q", ext, *folder, *mode)
		}
	}
}
