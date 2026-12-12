package servers

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stoppedProject(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	write(t, f, ".gosyncignore", []byte("node_modules/\n.env\n"))
	write(t, f, ".env", []byte("excluded"))
	write(t, f, "node_modules/local", []byte("excluded"))
	write(t, f, "code/main.go", []byte("package main\n"))
	write(t, f, "run.sh", []byte("#!/bin/sh\n"))
	checkBackup(t, os.Chmod(filepath.Join(f.dir, "run.sh"), 0751))
	checkBackup(t, os.Mkdir(filepath.Join(f.dir, "empty"), 0755))
	write(t, f, "empty.txt", nil)
	write(t, f, "obsolete", []byte("deleted"))
	checkBackup(t, os.Remove(filepath.Join(f.dir, "obsolete")))
	checkBackup(t, f.e.Rescan())
	if _, err := f.e.Backup(filepath.Join(t.TempDir(), "test.tar")); err == nil {
		t.Fatal("live engine exported")
	}
	f.e.Close()
	e, err := OpenStoredEngine(f.dir, f.state)
	checkBackup(t, err)
	f.e = e
	return f
}

func checkBackup(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestBackupRestoresProjectIndependently(t *testing.T) {
	f := stoppedProject(t)
	b := t.TempDir()
	file := filepath.Join(b, "project.tar")
	digest, err := f.e.Backup(file)
	checkBackup(t, err)
	data, err := os.ReadFile(file)
	checkBackup(t, err)
	if digest != fmt.Sprintf("%x", sha256.Sum256(data)) || bytes.Contains(data, []byte("excluded")) {
		t.Fatal("digest or exclusions")
	}
	info, err := os.Stat(file)
	checkBackup(t, err)
	if info.Mode().Perm()&0077 != 0 {
		t.Fatal("backup permissions")
	}
	if _, err = f.e.Backup(file); err == nil {
		t.Fatal("replaced existing backup")
	}
	checkBackup(t, os.Remove(filepath.Join(f.dir, "code/main.go")))
	dest := filepath.Join(b, "new")
	checkBackup(t, Recover(file, digest, dest))
	if err := Recover(file, digest, dest); err == nil {
		t.Fatal("accepted nonempty output")
	}
	for name, want := range map[string]string{"code/main.go": "package main\n", "empty.txt": "", "run.sh": "#!/bin/sh\n", ".gosyncignore": "node_modules/\n.env\n"} {
		got, err := os.ReadFile(filepath.Join(dest, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q %v", name, got, err)
		}
	}
	info, err = os.Stat(filepath.Join(dest, "run.sh"))
	checkBackup(t, err)
	if info.Mode().Perm() != 0751 {
		t.Fatal("lost executable mode")
	}
	info, err = os.Stat(filepath.Join(dest, "empty"))
	checkBackup(t, err)
	if !info.IsDir() {
		t.Fatal("empty directory missing")
	}
	for _, name := range []string{"obsolete", "node_modules", ".env", "MANIFEST"} {
		if _, err := os.Lstat(filepath.Join(dest, name)); !os.IsNotExist(err) {
			t.Fatal("unexpected recovery of", name)
		}
	}
	data[5] ^= 1
	checkBackup(t, os.WriteFile(file, data, 0600))
	for _, sum := range []string{digest, "", "invalid", strings.Repeat("0", 64)} {
		if err := Recover(file, sum, dest+"2"); err == nil {
			t.Fatal("accepted invalid archive")
		}
		if _, err := os.Stat(dest + "2"); !os.IsNotExist(err) {
			t.Fatal("left partial tree")
		}
	}
}

func TestBackupRefusesUnsafeOrStaleInput(t *testing.T) {
	f := stoppedProject(t)
	base := t.TempDir()
	link := filepath.Join(base, "workspace-link")
	checkBackup(t, os.Symlink(f.dir, link))
	for _, dir := range []string{f.dir, f.state, link, filepath.Join(base, "missing")} {
		if _, err := f.e.Backup(filepath.Join(dir, "backup.tar")); err == nil {
			t.Fatal("wrote to", dir)
		}
	}
	checkBackup(t, os.WriteFile(filepath.Join(f.dir, "code/main.go"), []byte("untracked offline change"), 0600))
	if _, err := f.e.Backup(filepath.Join(base, "new.tar")); err == nil {
		t.Fatal("published divergent workspace")
	}
}

func TestRecoverRejectsEscapesLinksAndDuplicates(t *testing.T) {
	for _, h := range []tar.Header{
		{Name: "../outside", Typeflag: tar.TypeReg},
		{Name: "/outside", Typeflag: tar.TypeReg},
		{Name: "alias", Typeflag: tar.TypeSymlink, Linkname: "../outside"},
		{Name: "duplicate", Typeflag: tar.TypeReg},
	} {
		var b bytes.Buffer
		w := tar.NewWriter(&b)
		checkBackup(t, w.WriteHeader(&tar.Header{Name: "duplicate", Typeflag: tar.TypeReg}))
		checkBackup(t, w.WriteHeader(&h))
		checkBackup(t, w.Close())
		base := t.TempDir()
		out := filepath.Join(base, "recovered")
		file := filepath.Join(base, "archive.tar")
		checkBackup(t, os.WriteFile(file, b.Bytes(), 0600))
		if err := Recover(file, fmt.Sprintf("%x", sha256.Sum256(b.Bytes())), out); err == nil {
			t.Fatal("accepted", h)
		}
		entries, err := os.ReadDir(base)
		checkBackup(t, err)
		if len(entries) != 1 {
			t.Fatal("left artifacts", entries)
		}
	}
}

func TestBackupGuardsCaseInsensitiveProject(t *testing.T) {
	base := t.TempDir()
	folder, state := filepath.Join(base, "files"), filepath.Join(base, "state")
	checkBackup(t, os.Mkdir(folder, 0700))
	if _, err := os.Stat(filepath.Join(base, "FILES")); os.IsNotExist(err) {
		t.Skip("requires a case-insensitive volume")
	} else if err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(base, "FILES", "private")
	if unsafe, err := NewEngine(folder, nested); err == nil {
		unsafe.Close()
		t.Fatal("created a private database inside the project")
	}
	if _, err := os.Lstat(nested); !os.IsNotExist(err) {
		t.Fatal("created directory before validation")
	}
	e, err := NewEngine(folder, state)
	checkBackup(t, err)
	checkBackup(t, os.Mkdir(filepath.Join(folder, "code"), 0700))
	checkBackup(t, e.Rescan())
	e.Close()
	e, err = OpenStoredEngine(folder, state)
	checkBackup(t, err)
	defer e.Close()
	for _, dir := range []string{"FILES", "FILES/code", "STATE"} {
		target := filepath.Join(base, dir, "private.tar")
		if _, err := e.Backup(target); err == nil {
			t.Fatalf("wrote through alias %s", dir)
		}
		if _, err := os.Lstat(target); !os.IsNotExist(err) {
			t.Fatal("archive created", target)
		}
	}
	_, err = e.Backup(filepath.Join(base, "safe.tar"))
	checkBackup(t, err)
}
