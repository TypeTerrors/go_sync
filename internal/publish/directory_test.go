package publish

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDirectoryDoesNotPublishIncompleteFiles(t *testing.T) {
	parent := t.TempDir()
	out := filepath.Join(parent, "keys")
	fail := errors.New("out of storage")
	err := Directory(out, ".stage-", func(stage *os.Root) error {
		if err := stage.WriteFile("first", []byte("partial"), 0600); err != nil {
			return err
		}
		if _, err := os.Lstat(out); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("visible during creation: %v", err)
		}
		return fail
	})
	if !errors.Is(err, fail) {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(parent); err != nil || len(entries) != 0 {
		t.Fatal("partial files left behind", entries, err)
	}
	if err := Directory(out, ".stage-", func(stage *os.Root) error {
		return stage.WriteFile("complete", []byte("retry"), 0600)
	}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(out, "complete")); err != nil || string(data) != "retry" {
		t.Fatal("retry failed", err)
	}
}

func TestDirectoryPreservesDestinationCreatedDuringBuild(t *testing.T) {
	out := filepath.Join(t.TempDir(), "project")
	err := Directory(out, ".stage-", func(stage *os.Root) error {
		if err := stage.WriteFile("unexpected", nil, 0600); err != nil {
			return err
		}
		// A plain rename would silently replace this empty directory.
		return os.Mkdir(out, 0700)
	})
	if err == nil {
		t.Fatal("replaced concurrently created directory")
	}
	if entries, err := os.ReadDir(out); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}
