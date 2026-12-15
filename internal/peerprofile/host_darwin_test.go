package peerprofile

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestHostLockRejectsSymlink(t *testing.T) {
	name := "gosync.test." + rand.Text()
	path := "/private/tmp/" + name + ".lock"
	target := filepath.Join(t.TempDir(), "private")
	if err := os.WriteFile(target, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	if f, err := tryHost(name); err == nil {
		f.Close()
		t.Fatal("followed a symlink in the system temporary directory")
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("changed permissions: %v, %v", info, err)
	}
}
