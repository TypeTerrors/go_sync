package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopLaunchDoesNotKeepCapturePipeOpen(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	cmd := desktopCommand(filepath.Join(t.TempDir(), "gosync-desktop"), []string{"--setup"}, w)
	if cmd.Stderr != nil {
		t.Fatal("detached tray retains the launcher's stderr pipe, preventing EOF")
	}
}

func TestDesktopLaunchPreservesLogRedirection(t *testing.T) {
	log, err := os.CreateTemp(t.TempDir(), "tray-log")
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd := desktopCommand(filepath.Join(t.TempDir(), "gosync-desktop"), nil, log)
	if cmd.Stderr != log {
		t.Fatal("explicit log file was discarded")
	}
}
