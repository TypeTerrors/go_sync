//go:build linux || darwin

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestTerminalExitOnlySuppressesExpectedCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	wrapped := fmt.Errorf("detach: %w", context.Canceled)
	if err := terminalExit(ctx, wrapped); err != wrapped {
		t.Fatal("an unrelated cancellation was hidden", err)
	}
	cancel()
	if err := terminalExit(ctx, wrapped); err != nil {
		t.Fatal("normal detach returned an error", err)
	}
	if err := terminalExit(ctx, context.DeadlineExceeded); err != context.DeadlineExceeded {
		t.Fatal("unexpected failure was hidden", err)
	}
}

func TestControlStateUsesConfigRelativePathWithoutCreatingHistory(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct{ name, body string }{
		{"default.yaml", "sync-folder: ./downloads\nstate-dir: ./state\n"},
		{"legacy.json", `{"sync-folder":"./downloads","state-dir":"./state"}`},
	} {
		path := filepath.Join(root, tc.name)
		if err := os.WriteFile(path, []byte(tc.body), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := controlState("", path)
		if err != nil || got != filepath.Join(root, "state") {
			t.Fatal(got, err)
		}
		if _, err = os.Stat(got); !os.IsNotExist(err) {
			t.Fatal("local control initialized daemon state", err)
		}
	}
	implicit := filepath.Join(root, "implicit.yaml")
	if err := os.WriteFile(implicit, []byte("sync-folder: ./downloads\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := controlState("", implicit); err == nil {
		t.Fatal("selected implicit working-directory state")
	}
	explicit := filepath.Join(root, "explicit")
	if got, err := controlState(explicit, ""); err != nil || got != explicit {
		t.Fatal(got, err)
	}
	for _, path := range []string{filepath.Join(root, "default.yaml"), filepath.Join(root, "missing.yaml")} {
		if got, err := controlState(explicit, path); err == nil || got != "" || os.IsNotExist(err) {
			t.Fatalf("conflicting selectors must fail before resolving either path: %q, %v", got, err)
		}
	}
	if _, err := os.Stat(explicit); !os.IsNotExist(err) {
		t.Fatal("choosing a controller created the explicit state directory", err)
	}
}
