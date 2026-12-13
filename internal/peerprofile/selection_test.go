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

func TestWizardSelectionRequiresExistingDirectoryAndValidRole(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "profile-1234")
	if lock, err := LockExisting(t.Context(), profile); err == nil {
		lock.Close()
		t.Fatal("a removed profile was replaced")
	}
	if _, err := os.Lstat(profile); !os.IsNotExist(err) {
		t.Fatal("missing profile was created", err)
	}
	if err := os.Symlink(dir, profile); err != nil {
		t.Fatal(err)
	}
	if lock, err := LockExisting(t.Context(), profile); err == nil {
		lock.Close()
		t.Fatal("redirected profile locked")
	}
	for _, selection := range []Selection{{Config: "/workspace", Launch: Service}, {Profile: profile, Launch: "unexpected"}} {
		if err := Save(dir, selection); err == nil {
			t.Fatal("invalid launch preference accepted")
		}
	}
}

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
