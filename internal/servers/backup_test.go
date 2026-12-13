package servers

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
)

func stoppedProject(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	write(t, f, ".gosyncignore", []byte("node_modules/\n.env\n"))
	write(t, f, ".env", []byte("excluded"))
	write(t, f, "node_modules/local", []byte("excluded"))
	write(t, f, "code/main.go", []byte("package main\n"))
	write(t, f, "code/pkg/model/id.go", []byte("package model\n"))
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
	nested := "code/pkg/model/id.go"
	before, err := os.Stat(filepath.Join(f.dir, nested))
	checkBackup(t, err)
	after, err := os.Stat(filepath.Join(dest, nested))
	checkBackup(t, err)
	if before.ModTime().UnixMilli() != after.ModTime().UnixMilli() || before.Mode() != after.Mode() {
		t.Fatalf("metadata changed during restore: %v, %v", before, after)
	}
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
		{Name: "DuPlicatE", Typeflag: tar.TypeReg},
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

func TestBackupCheckRequiresStoredGeneration(t *testing.T) {
	data := []byte("readable through the old handle")
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	for _, op := range []string{"removed", "replaced", "retouched"} {
		t.Run(op, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "stored.age")
			checkBackup(t, os.WriteFile(path, data, 0600))
			f, err := os.Open(path)
			checkBackup(t, err)
			defer f.Close()
			info, err := f.Stat()
			checkBackup(t, err)
			if op == "retouched" {
				when := info.ModTime().Add(-time.Hour)
				checkBackup(t, os.Chtimes(path, when, when))
			} else {
				if err := os.Rename(path, path+".previous"); err != nil {
					if runtime.GOOS == "windows" && os.IsPermission(err) {
						t.Skip("platform locks the open generation")
					}
					t.Fatal(err)
				}
				if op == "replaced" {
					checkBackup(t, os.WriteFile(path, data, 0600))
					checkBackup(t, os.Chtimes(path, info.ModTime(), info.ModTime()))
				}
			}
			if err := verifyOpenedArchive(f, info, digest); err == nil || !strings.Contains(err.Error(), "verification") {
				t.Fatalf("stale handle for %s archive: %v", op, err)
			}
		})
	}
}

func TestEncryptedBackupAndRecovery(t *testing.T) {
	f := stoppedProject(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "store.tar.age")
	first, err := age.GenerateHybridIdentity()
	checkBackup(t, err)
	spare, err := age.GenerateHybridIdentity()
	checkBackup(t, err)
	unrelated, err := age.GenerateHybridIdentity()
	checkBackup(t, err)
	if _, err = f.e.Backup(file); err == nil {
		t.Fatal("wrote plaintext under an encrypted name")
	}
	sum, err := f.e.Backup(file, first.Recipient(), spare.Recipient())
	checkBackup(t, err)
	original, err := os.ReadFile(file)
	checkBackup(t, err)
	if fmt.Sprintf("%x", sha256.Sum256(original)) != sum || !bytes.HasPrefix(original, []byte("age-encryption.org/v1\n")) ||
		bytes.Contains(original, []byte("code/main.go")) || bytes.Contains(original, []byte("package main")) {
		t.Fatal("expected the hash of a standard encrypted archive")
	}
	if _, err = f.e.Backup(file, first.Recipient()); err == nil {
		t.Fatal("replaced encrypted archive")
	}
	again, err := os.ReadFile(file)
	checkBackup(t, err)
	if !bytes.Equal(original, again) {
		t.Fatal("existing archive changed")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatal("left temporary files", err)
	}

	for i, id := range []age.Identity{first, spare} {
		out := filepath.Join(dir, fmt.Sprintf("restore-%d", i))
		checkBackup(t, Recover(file, sum, out, id))
		got, err := os.ReadFile(filepath.Join(out, "code/main.go"))
		checkBackup(t, err)
		if string(got) != "package main\n" {
			t.Fatal("wrong contents")
		}
		if _, err := os.Stat(filepath.Join(out, ".env")); !os.IsNotExist(err) {
			t.Fatal("included ignored file")
		}
	}
	out := filepath.Join(dir, "blocked")
	for _, ids := range [][]age.Identity{nil, {unrelated}} {
		if err := Recover(file, sum, out, ids...); err == nil {
			t.Fatal("accepted absent or wrong identity")
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatal("created an unverified recovery")
		}
	}
	corrupt := bytes.Clone(original)
	corrupt[len(corrupt)-1] ^= 1
	checkBackup(t, os.WriteFile(file, corrupt, 0600))
	// Even a candidate digest computed over damaged data cannot bypass
	// age's authentication of the final encrypted chunk.
	for _, digest := range []string{sum, fmt.Sprintf("%x", sha256.Sum256(corrupt))} {
		if err := Recover(file, digest, out, first); err == nil {
			t.Fatal("accepted damaged archive")
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatal("left unauthenticated data")
		}
	}
}

func TestRecoveryPublicationRace(t *testing.T) {
	f := stoppedProject(t)
	b := t.TempDir()
	file := filepath.Join(b, "one.tar")
	digest, err := f.e.Backup(file)
	checkBackup(t, err)
	target := filepath.Join(b, "clean")
	checkBackup(t, os.Mkdir(target, 0700))
	if err := Recover(file, digest, target); err == nil {
		t.Fatal("replaced existing empty folder")
	}
	checkBackup(t, os.Remove(target))
	results := make(chan error, 4)
	for range cap(results) {
		go func() { results <- Recover(file, digest, target) }()
	}
	var successes int
	for range cap(results) {
		if err := <-results; err == nil {
			successes++
		} else if !strings.Contains(err.Error(), "new recovery directory") {
			t.Error(err)
		}
	}
	files, err := os.ReadDir(b)
	checkBackup(t, err)
	if successes != 1 || len(files) != 2 {
		t.Fatalf("%d successful recoveries and %d entries", successes, len(files))
	}
	text, err := os.ReadFile(filepath.Join(target, "code/main.go"))
	checkBackup(t, err)
	if string(text) != "package main\n" {
		t.Fatal("wrong winner")
	}
}

func TestRecoverRefusesEmptyStream(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "missing.tar")
	checkBackup(t, os.WriteFile(file, nil, 0600))
	if err := Recover(file, fmt.Sprintf("%x", sha256.Sum256(nil)), filepath.Join(dir, "result")); err == nil {
		t.Fatal("accepted empty stream as a valid backup")
	}
	list, err := os.ReadDir(dir)
	checkBackup(t, err)
	if len(list) != 1 {
		t.Fatal("left partial output")
	}
}
