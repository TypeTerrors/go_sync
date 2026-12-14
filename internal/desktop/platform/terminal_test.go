//go:build linux || darwin

package platform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestTransferArgumentsKeepUnusualPathsAsArguments(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(root, "GoSync ' `do not execute` $(false)")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(root, "state ' ; $(false)")
	args, err := transferArguments(binary, state, true)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{binary, "tui", "--state-dir", state, "--new"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("argv changed: %q", args)
	}
	peer := strings.Repeat("a", 32)
	args, err = downloadArguments(binary, state, root, "", peer)
	if err != nil || !reflect.DeepEqual(args, []string{binary, "downloads", "--profile", root, "--peer-settings", peer}) {
		t.Fatalf("receiver argv changed: %q, %v", args, err)
	}
	args, err = downloadArguments(binary, state, "", "job", peer)
	if err != nil || !reflect.DeepEqual(args, []string{binary, "downloads", "--state-dir", state, "--job", "job", "--device", peer}) {
		t.Fatalf("job argv changed: %q, %v", args, err)
	}
	for _, bad := range []string{"", "relative", "/line\nbreak", "/nul\x00"} {
		if _, err = transferArguments(binary, bad, false); err == nil {
			t.Fatalf("accepted invalid state %q", bad)
		}
	}
	if _, err = transferArguments(filepath.Join(root, "missing"), state, false); err == nil {
		t.Fatal("accepted missing CLI")
	}
}

func TestTerminalSelectionAndSafeMacShellEscaping(t *testing.T) {
	args := []string{"/Applications/GoSync's app/gosync", "tui", "--state-dir", "/state/$(touch /tmp/not-executed)", "--new"}
	for _, terminal := range []string{"gnome-terminal", "konsole", "xfce4-terminal", "x-terminal-emulator", "xterm"} {
		t.Run(terminal, func(t *testing.T) {
			lookup := func(name string) (string, error) {
				if name == terminal {
					return "/bin/" + name, nil
				}
				return "", os.ErrNotExist
			}
			command, err := transferTerminal("linux", args, lookup)
			if err != nil || !reflect.DeepEqual(command.args[1:], args) {
				t.Fatalf("command %+v error %v", command, err)
			}
		})
	}
	command, err := transferTerminal("darwin", args, func(name string) (string, error) { return "/usr/bin/" + name, nil })
	if err != nil || !reflect.DeepEqual(command.args[2:], args) {
		t.Fatalf("mac argv %+v %v", command, err)
	}
	if !strings.Contains(command.args[1], "quoted form of (argument as text)") || strings.Contains(command.args[1], args[0]) {
		t.Fatal("paths interpolated into AppleScript")
	}
	_, err = transferTerminal("linux", args, func(string) (string, error) { return "", os.ErrNotExist })
	if err == nil || !strings.Contains(err.Error(), "install GNOME Terminal") {
		t.Fatal("missing terminal error not actionable")
	}
}

func TestTerminalSurvivesTrayContextCancellation(t *testing.T) {
	root := t.TempDir()
	gate := filepath.Join(root, "release")
	marker := filepath.Join(root, "alive")
	if err := unix.Mkfifo(gate, 0600); err != nil {
		t.Fatal(err)
	}
	// Hold both ends so the signal can be queued even if the shell has
	// not started reading yet. It must not write the marker before cancel.
	release, err := os.OpenFile(gate, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer release.Close()
	cmd := terminalCommand{"/bin/sh", []string{
		"-c", "read message < \"$1\" && printf %s \"$message\" > \"$2\"", "terminal", gate, marker,
	}}
	ctx, cancel := context.WithCancel(context.Background())
	err = startTransferTerminal(ctx, cmd, time.Millisecond)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := release.WriteString("alive\n"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(marker); err == nil && string(data) == "alive" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("terminal did not acknowledge the post-cancellation signal")
}

func TestTerminalErrorsAndPreCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := startTransferTerminal(ctx, terminalCommand{"/bin/true", nil}, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("ignored cancellation: %v", err)
	}
	if err := startTransferTerminal(context.Background(), terminalCommand{"/bin/sh", []string{"-c", "exit 1"}}, time.Second); err == nil || !strings.Contains(err.Error(), "desktop session") {
		t.Fatalf("lost failed launch: %v", err)
	}
}
