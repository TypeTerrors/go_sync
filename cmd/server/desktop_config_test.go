package main

import (
	"encoding/json"
	"github.com/TypeTerrors/go_sync/internal/configfile"
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopDescriptionUsesDaemonParsingWithoutOpeningState(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "legacy.json")
	if err := os.WriteFile(config, []byte(`{"sync-folder":"shared","state-dir":"history","insecure":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	out, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = out
	defer func() { os.Stdout = original; out.Close() }()
	if err = runDaemon([]string{"--config", config}, true); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(out.Name())
	var description configfile.Description
	if err = json.Unmarshal(data, &description); err != nil {
		t.Fatal(err, string(data))
	}
	if description.StateDir != filepath.Join(dir, "history") || !description.ExplicitState || !description.Insecure {
		t.Fatal(description)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if description.ReceiveMode != "automatic" || description.ReceiveFolder != filepath.Join(home, "GoSync Incoming") {
		t.Fatalf("legacy configs must receive into the standard inbox automatically: %+v", description)
	}
	if _, err = os.Stat(description.StateDir); !os.IsNotExist(err) {
		t.Fatal("configuration read opened or created history")
	}
}

func TestReceivingDescriptionRespectsRelativeFolderAndExplicitModes(t *testing.T) {
	for _, mode := range []string{"automatic", "manual", "off"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "profile.yaml")
			data := "sync-folder: shared\nstate-dir: history\ninsecure: true\nreceive-folder: Incoming\nreceive-mode: " + mode + "\n"
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			out, err := os.CreateTemp(t.TempDir(), "description")
			if err != nil {
				t.Fatal(err)
			}
			original := os.Stdout
			os.Stdout = out
			defer func() { os.Stdout = original; out.Close() }()
			if err := runDaemon([]string{"--config", path}, true); err != nil {
				t.Fatal(err)
			}
			result, err := os.ReadFile(out.Name())
			if err != nil {
				t.Fatal(err)
			}
			var cfg configfile.Description
			if err := json.Unmarshal(result, &cfg); err != nil {
				t.Fatal(err)
			}
			if cfg.ReceiveMode != mode || cfg.ReceiveFolder != filepath.Join(dir, "Incoming") || !cfg.Insecure {
				t.Fatalf("receiving settings changed or were not resolved: %+v", cfg)
			}
			for _, directory := range []string{cfg.ReceiveFolder, cfg.StateDir, cfg.Folder} {
				if _, err := os.Stat(directory); !os.IsNotExist(err) {
					t.Fatalf("reading configuration created %s", directory)
				}
			}
		})
	}
}

func TestInvalidReceivingModeDoesNotStartOrCreateState(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state")
	if err := runDaemon([]string{"--sessions-only", "--insecure", "--state-dir", state, "--receive-mode", "typo"}, false); err == nil {
		t.Fatal("invalid receiving mode started a daemon")
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("invalid configuration created state")
	}
}
