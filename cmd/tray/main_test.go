//go:build desktop && (linux || darwin)

package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/version"
)

func TestVersionDoesNotNeedCompanionOrGUI(t *testing.T) {
	// A go test executable has no sibling gosync daemon. Returning successfully
	// proves version inspection precedes companion lookup and GUI/setup access.
	var output bytes.Buffer
	if err := runArgs([]string{"--version"}, &output); err != nil {
		t.Fatal(err)
	}
	if got, want := output.String(), "GoSync Desktop "+version.Summary()+"\n"; got != want {
		t.Fatalf("version output = %q, want %q", got, want)
	}
}

type brokenVersionOutput struct{}

func (brokenVersionOutput) Write([]byte) (int, error) { return 0, errors.New("closed output") }

func TestVersionOutputFailureAndExtraArguments(t *testing.T) {
	if err := runArgs([]string{"--version"}, brokenVersionOutput{}); err == nil || !strings.Contains(err.Error(), "closed output") {
		t.Fatal("lost version output failure", err)
	}
	if err := runArgs([]string{"--version", "extra"}, &bytes.Buffer{}); err == nil {
		t.Fatal("extra arguments unexpectedly started the GUI")
	}
}
