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
