//go:build desktop && linux

package ui

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestDisplayLifetime(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("DISPLAY", ":17.0")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	if path := localDisplay(); path != "/tmp/.X11-unix/X17" {
		t.Fatal(path)
	}
	t.Setenv("DISPLAY", "localhost:10.0")
	if localDisplay() != "" {
		t.Fatal("mistook forwarded display for local")
	}
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	t.Setenv("WAYLAND_DISPLAY", "wayland-7")
	path := filepath.Join(dir, "wayland-7")
	if localDisplay() != path || displayEnded(path) != nil {
		t.Fatal("missing socket")
	}
	original, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer original.Close()
	ended := displayEnded(path)
	if ended == nil || ended() {
		t.Fatal("closed a live display")
	}
	if err = os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if !ended() {
		t.Fatal("ignored logout")
	}
	replacement, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	if !ended() {
		t.Fatal("stale tray retained lock on new display")
	}
}
