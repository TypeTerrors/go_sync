//go:build desktop && linux

package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/desktop/platform"
	"golang.org/x/sys/unix"
)

func TestIncomingFolderChangeRequiresStoppedServiceAndUnownedState(t *testing.T) {
	a, dir := receivingApp(t)
	folder := filepath.Join(dir, "Incoming")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	active := "active"
	var commands []string
	a.native = &platform.Native{Home: dir, ConfigHome: dir, Run: receivingRunner(func(_ context.Context, name string, args ...string) (string, error) {
		command := name + " " + strings.Join(args, " ")
		commands = append(commands, command)
		return "LoadState=loaded\nActiveState=" + active + "\nMainPID=0\n", nil
	})}
	original, _ := os.ReadFile(a.path)
	for _, state := range []string{"active", "activating", "unknown"} {
		active = state
		if err := a.changeReceiveFolder(context.Background(), folder); err == nil {
			t.Fatal("changed inbox while service", state)
		}
	}
	active = "inactive"
	if err := os.Mkdir(a.cfg.StateDir, 0700); err != nil {
		t.Fatal(err)
	}
	lock, err := os.Open(a.cfg.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if err = a.changeReceiveFolder(context.Background(), folder); err == nil {
		t.Fatal("changed inbox while an independent daemon owns state")
	}
	unix.Flock(int(lock.Fd()), unix.LOCK_UN)
	data, _ := os.ReadFile(a.path)
	if string(data) != string(original) {
		t.Fatal("rejected edits changed configuration")
	}
	history := filepath.Join(a.cfg.StateDir, "sessions.json")
	if err := os.WriteFile(history, []byte("existing session history"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.changeReceiveFolder(context.Background(), folder); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(history)
	if string(data) != "existing session history" {
		t.Fatal("changed existing session history")
	}
	for _, command := range commands {
		if !strings.HasPrefix(command, "systemctl --user show ") {
			t.Fatal("folder selection mutated service", command)
		}
	}
}

func TestStandaloneChooserKeepsDownloadSettings(t *testing.T) {
	a, dir := receivingApp(t)
	profile := filepath.Join(dir, "standalone")
	incoming := filepath.Join(dir, "incoming")
	for _, d := range []string{profile, incoming, filepath.Join(profile, "state")} {
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	a.cfg.Profile = profile
	a.cfg.StateDir = filepath.Join(profile, "state")
	a.path = profile
	a.native = &platform.Native{Home: dir, ConfigHome: dir}
	prefs := filepath.Join(profile, "host-options.json")
	if err := os.WriteFile(prefs, []byte(`{"folder":"/original","receive-mode":"manual"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.changeReceiveFolder(t.Context(), incoming); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(prefs)
	if err != nil || !strings.Contains(string(b), incoming) || !strings.Contains(string(b), "/original") || !strings.Contains(string(b), "manual") || a.cfg.ReceiveFolder != incoming {
		t.Fatalf("options %s: %v", b, err)
	}
}
