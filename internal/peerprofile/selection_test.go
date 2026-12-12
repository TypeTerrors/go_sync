//go:build linux || darwin

package peerprofile

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSelectionMigrationAndUnavailableProfile(t *testing.T) {
	dir := t.TempDir()
	save := func(name string, val any) string {
		t.Helper()
		name = filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(val)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	first, err := Resolve(dir)
	if err != nil || first.Profile != filepath.Join(dir, "cascade") {
		t.Fatal(first, err)
	}
	if _, err = os.Stat(first.Profile); !os.IsNotExist(err) {
		t.Fatal("read created profile")
	}
	config := save("default.json", nil)
	save("desktop.json", Selection{Config: config})
	if got, err := Resolve(dir); err != nil || got.Config != config {
		t.Fatal(got, err)
	}
	identity := save("cascade/group/identity/peer.pem", nil)
	if _, err = Resolve(dir); err == nil {
		t.Fatal("automatically chose between identities")
	}
	if err = Save(dir, first); err != nil {
		t.Fatal(err)
	}
	if got, err := Resolve(dir); err != nil || got != first {
		t.Fatal(got, err)
	}
	if err = os.Remove(identity); err != nil {
		t.Fatal(err)
	}
	if _, err = Resolve(dir); err == nil {
		t.Fatal("unavailable profile silently changed selection")
	}
}

func TestProfileLock(t *testing.T) {
	dir := t.TempDir()
	f, err := Lock(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err = Lock(ctx, dir); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
