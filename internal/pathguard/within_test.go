package pathguard

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveNewPath(t *testing.T) {
	dir := t.TempDir()
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(".", alias); err != nil {
		t.Fatal(err)
	}
	if got, err := Resolve(filepath.Join(alias, "fresh", "state")); err != nil || got != filepath.Join(root, "fresh", "state") {
		t.Fatalf("resolve new path: %q, %v", got, err)
	}
	if err := os.Symlink("missing", filepath.Join(dir, "dangling")); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(filepath.Join(alias, "dangling", "state")); err == nil {
		t.Fatal("accepted a dangling symlink as an ordinary new directory")
	}
}

func TestWithin(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "Files")
	nested := filepath.Join(root, "project")
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	check := func(base, target string, want bool) {
		t.Helper()
		if got, err := Within(base, target); err != nil || got != want {
			t.Fatalf("Within(%q, %q) = %v, %v, want %v", base, target, got, err, want)
		}
	}
	check(root, root, true)
	check(root, nested, true)
	check(root, filepath.Join(nested, "new", "archive.tar"), true)
	check(nested, root, false)
	check(root, filepath.Join(parent, "FilesMore", "x"), false)
	check(filepath.Join(parent, "new"), filepath.Join(parent, "NEW", "settings.json"), true)
	check(filepath.Join(parent, "new"), filepath.Join(root, "new", "settings.json"), false)
	check(filepath.Join(root, "new"), filepath.Join(root, "other", "settings.json"), false)

	alternate := filepath.Join(parent, "FILES")
	if _, err := os.Stat(alternate); os.IsNotExist(err) {
		if err := os.Mkdir(alternate, 0700); err != nil {
			t.Fatal(err)
		}
		check(root, filepath.Join(alternate, "backup.tar"), false)
	} else {
		check(root, filepath.Join(alternate, "project", "backup.tar"), true)
	}
}

func TestLinks(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "workspace")
	nested := filepath.Join(root, "code")
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(parent, "alias")
	if err := os.Symlink(nested, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	path := filepath.Join(alias, "new", "backup.tar")
	if ok, err := Within(root, path); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := os.Remove(nested); err != nil {
		t.Fatal(err)
	}
	if _, err := Within(root, path); err == nil {
		t.Fatal("accepted a dangling symlink")
	}
}
