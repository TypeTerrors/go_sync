package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/servers"
)

func TestPruningPreservesUnscannedChanges(t *testing.T) {
	folder, state := t.TempDir(), t.TempDir()
	file := filepath.Join(folder, "Notes.txt")
	if err := os.WriteFile(file, []byte("saved"), 0600); err != nil {
		t.Fatal(err)
	}
	engine, err := servers.NewEngine(folder, state, servers.WithBootstrap("seed"))
	if err != nil {
		t.Fatal(err)
	}
	before := engine.StoredManifest().Files[0].Hash
	engine.Close()
	if err := os.WriteFile(file, []byte("changed while stopped"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := pruneCommand([]string{"--sync-folder", folder, "--state-dir", state, "--older-than", "720h"}); err != nil {
		t.Fatal(err)
	}
	engine, err = servers.OpenStoredEngine(folder, state)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	issues, err := engine.Verify()
	if err != nil || len(issues) != 1 || issues[0].Path != "Notes.txt" || engine.StoredManifest().Files[0].Hash != before {
		t.Fatalf("prune silently accepted an offline edit: %v, %v", issues, err)
	}
}

func TestOfflineCommandsRequireExistingFolder(t *testing.T) {
	state := t.TempDir()
	engine, err := servers.NewEngine(t.TempDir(), state)
	if err != nil {
		t.Fatal(err)
	}
	engine.Close()
	for _, command := range []string{"prune", "verify", "inspect", "history", "restore"} {
		t.Run(command, func(t *testing.T) {
			folder := filepath.Join(t.TempDir(), "missing")
			args := []string{"--sync-folder", folder, "--state-dir", state}
			var err error
			if command == "prune" {
				err = pruneCommand(args)
			} else {
				err = maintenanceCommand(command, args)
			}
			if err == nil {
				t.Fatal("expected a missing workspace to be rejected")
			}
			if _, err = os.Stat(folder); !os.IsNotExist(err) {
				t.Fatalf("maintenance created a missing workspace: %v", err)
			}
		})
	}
}

func TestPruneRejectsMissingHistoryAndTrailingArguments(t *testing.T) {
	folder := t.TempDir()
	state := filepath.Join(t.TempDir(), "uninitialized")
	args := []string{"--sync-folder", folder, "--state-dir", state}
	if err := pruneCommand(args); err == nil {
		t.Fatal("opened an uninitialized history directory")
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatalf("created state during maintenance: %v", err)
	}
	engine, err := servers.NewEngine(folder, state)
	if err != nil {
		t.Fatal(err)
	}
	engine.Close()
	if err = pruneCommand(append(args, "unexpected")); err == nil {
		t.Fatal("ignored extra arguments to prune")
	}
}
