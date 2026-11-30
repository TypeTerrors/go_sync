//go:build desktop && (linux || darwin)

package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TypeTerrors/go_sync/internal/configfile"
	desktopconfig "github.com/TypeTerrors/go_sync/internal/desktop/config"
	"github.com/TypeTerrors/go_sync/internal/desktop/status"
)

type receivingRunner func(context.Context, string, ...string) (string, error)

func (r receivingRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	return r(ctx, name, args...)
}

func receivingApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	a := &App{store: desktopconfig.Store{Dir: filepath.Join(dir, "private")}}
	descriptions := map[string]configfile.Description{}
	for _, name := range []string{"current", "previous"} {
		cfg := configfile.Description{ConfigPath: filepath.Join(dir, name+".json"), Folder: filepath.Join(dir, name+"-sync"), StateDir: filepath.Join(dir, name+"-state")}
		data, _ := json.Marshal(cfg)
		if err := os.WriteFile(cfg.ConfigPath, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := a.store.Select(cfg.ConfigPath); err != nil {
			t.Fatal(err)
		}
		descriptions[cfg.ConfigPath] = cfg
		if name == "current" {
			a.path, a.cfg = cfg.ConfigPath, cfg
		}
	}
	a.client = desktopconfig.Client{Binary: "fake-daemon", Run: receivingRunner(func(_ context.Context, name string, args ...string) (string, error) {
		if name != "fake-daemon" || len(args) != 3 || args[0] != "config" || args[1] != "--config" {
			return "", fmt.Errorf("unexpected mutation: %s %v", name, args)
		}
		cfg, ok := descriptions[args[2]]
		if !ok {
			return "", fmt.Errorf("unknown profile")
		}
		data, err := json.Marshal(cfg)
		return string(data), err
	})}
	return a, dir
}

func TestIncomingFolderRejectsEveryKnownProfileAndPrivateRoot(t *testing.T) {
	a, dir := receivingApp(t)
	for _, candidate := range []string{dir, a.store.Dir, filepath.Join(a.store.Dir, "nested"), filepath.Join(dir, "previous-sync", "nested"), filepath.Join(dir, "previous-state"), a.cfg.Folder, a.cfg.StateDir} {
		if _, err := a.validateReceiveFolder(context.Background(), candidate); err == nil {
			t.Fatalf("accepted reserved folder %q", candidate)
		}
	}
	root := filepath.Join(dir, "Inbox", "future")
	canonicalDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := a.validateReceiveFolder(context.Background(), root); err != nil || got != filepath.Join(canonicalDir, "Inbox", "future") {
		t.Fatal(got, err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("validation created folders", err)
	}
	if err := os.MkdirAll(a.cfg.Folder, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(a.cfg.Folder, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := a.validateReceiveFolder(context.Background(), filepath.Join(alias, "not-created")); err == nil {
		t.Fatal("symlink bypassed permanent-folder protection")
	}
}

func TestIncomingFolderRefusesUnverifiableKnownConfiguration(t *testing.T) {
	a, dir := receivingApp(t)
	if err := a.store.Select(filepath.Join(dir, "missing.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.validateReceiveFolder(context.Background(), filepath.Join(dir, "Inbox")); err == nil {
		t.Fatal("unresolved old profile ignored")
	}
}

func TestReceivingSettingsExposeActualPolicyAndNoSyntheticDefaults(t *testing.T) {
	for _, mode := range []string{"automatic", "manual", "off", ""} {
		cfg := configfile.Description{ReceiveFolder: "/incoming", ReceiveMode: mode}
		data := windowData("/config", cfg, status.Model{}, status.Service{State: status.Stopped}, time.Now())
		if data["receiveFolder"] != cfg.ReceiveFolder || data["receiveMode"] != mode {
			t.Fatal(data)
		}
	}
	data := windowData("", configfile.Description{}, status.Model{}, status.Service{}, time.Now())
	if data["receiveFolder"] != "" || data["receiveMode"] != "" {
		t.Fatal("invented receiving policy", data)
	}
}
