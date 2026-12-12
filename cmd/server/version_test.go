package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/version"
)

func TestVersionAndHelpWorkWithoutConfigurationOrHome(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"--version", "-version", "version", "--help", "-help", "-h"} {
		t.Run(arg, func(t *testing.T) {
			work := t.TempDir()
			config := t.TempDir()
			if err := os.MkdirAll(filepath.Join(config, "gosync"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(config, "gosync/default.yaml"), []byte("deliberately invalid: ["), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(executable, "-test.run=^TestVersionCLIHelper$")
			cmd.Dir = work // Version identity must not depend on a nearby checkout.
			for _, entry := range os.Environ() {
				name, _, _ := strings.Cut(entry, "=")
				if !strings.EqualFold(name, "HOME") && !strings.EqualFold(name, "USERPROFILE") && name != "XDG_CONFIG_HOME" {
					cmd.Env = append(cmd.Env, entry)
				}
			}
			args, _ := json.Marshal([]string{arg})
			cmd.Env = append(cmd.Env, "GOSYNC_VERSION_TEST_ARGS="+string(args), "XDG_CONFIG_HOME="+config)
			output, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(output), "GoSync "+version.Summary()) {
				t.Fatalf("%s: %v\n%s", arg, err, output)
			}
			if strings.Contains(arg, "version") {
				if strings.TrimSpace(string(output)) != "GoSync "+version.Summary() {
					t.Fatalf("unexpected version output: %s", output)
				}
			} else if !strings.Contains(string(output), "Setup: gosync init") {
				t.Fatal("version banner replaced command help", string(output))
			}
			files, err := os.ReadDir(work)
			if err != nil || len(files) != 0 {
				t.Fatal("version/help created daemon state", files, err)
			}
		})
	}
}

func TestVersionCLIHelper(t *testing.T) {
	raw := os.Getenv("GOSYNC_VERSION_TEST_ARGS")
	if raw == "" {
		return
	}
	var args []string
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		t.Fatal(err)
	}
	os.Args = append([]string{"gosync"}, args...)
	if err := run(); err != nil && err != flag.ErrHelp {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestCommandHelpLeavesProfilesAlone(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ command, example string }{
		{"session", "session create"}, {"trust", "trust issue"}, {"destinations", "destinations add"}, {"peer", "peer start"}, {"downloads", "downloads add"}, {"tui", "-session"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			home := t.TempDir()
			args, _ := json.Marshal([]string{tc.command, "--help"})
			cmd := exec.Command(executable, "-test.run=^TestVersionCLIHelper$")
			cmd.Dir = home
			cmd.Env = append(os.Environ(), "GOSYNC_VERSION_TEST_ARGS="+string(args), "HOME="+home, "XDG_CONFIG_HOME="+home)
			data, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(data), tc.example) {
				t.Fatalf("help: %v %s", err, data)
			}
			entries, err := os.ReadDir(home)
			if err != nil || len(entries) != 0 {
				t.Fatal("help changed fresh home", entries, err)
			}
		})
	}
}

func TestFolderControlsRejectAmbiguousTargets(t *testing.T) {
	for _, fn := range []func([]string) error{sessionCommand, tuiCommand} {
		if err := fn([]string{"--help"}); err != nil && err != flag.ErrHelp {
			t.Fatal(err)
		}
	}
	args := []string{"--config", "Service.json", "--state-dir", "State"}
	if err := sessionCommand(append([]string{"permanent-stop"}, args...)); err == nil || !strings.Contains(err.Error(), "choose one") {
		t.Fatal(err)
	}
	for _, args := range [][]string{args, {"--new", "--session", "test"}} {
		if err := tuiCommand(args); err == nil || !strings.Contains(err.Error(), "choose one") {
			t.Fatal(err)
		}
	}
}
