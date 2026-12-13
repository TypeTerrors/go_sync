package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/TypeTerrors/go_sync/internal/servers"
)

func TestBackupAgeKeysStaySeparate(t *testing.T) {
	base := t.TempDir()
	missing := filepath.Join(base, "absent-device")
	if err := backupCommand([]string{"keygen", "--out", filepath.Join(missing, "keys")}); err == nil {
		t.Fatal("created missing drive path")
	}
	if _, err := os.Lstat(missing); !os.IsNotExist(err) {
		t.Fatal("created absent storage", err)
	}
	vault := filepath.Join(base, "offline")
	generate := []string{"keygen", "--out", vault}
	if err := backupCommand(generate); err != nil {
		t.Fatal(err)
	}
	keyfile := filepath.Join(vault, "identity.key")
	recipient := filepath.Join(vault, "recipient.txt")
	key, err := os.ReadFile(keyfile)
	if err != nil || !bytes.HasPrefix(key, []byte("AGE-SECRET-KEY-PQ-")) {
		t.Fatal("missing age identity", err)
	}
	if err = backupCommand(generate); err == nil {
		t.Fatal("replaced recovery identity")
	}
	if again, err := os.ReadFile(keyfile); err != nil || !bytes.Equal(key, again) {
		t.Fatal("key changed")
	}
	if runtime.GOOS != "windows" {
		for _, name := range []string{vault, keyfile, recipient} {
			if info, err := os.Stat(name); err != nil || info.Mode().Perm()&0077 != 0 {
				t.Fatal("not private", err)
			}
		}
	}
	pub, err := os.ReadFile(recipient)
	if err != nil || !bytes.HasPrefix(pub, []byte("age1pq1")) || bytes.Contains(pub, key) {
		t.Fatal("invalid public file", err)
	}

	files, state := filepath.Join(base, "project"), filepath.Join(base, "state")
	e, err := servers.NewEngine(files, state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(files, "test.txt"), []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.Rescan(); err != nil {
		t.Fatal(err)
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(base, "copy.tar.age")
	args := []string{"--sync-folder", files, "--state-dir", state, "--out", out, "--age-recipients"}
	empty := filepath.Join(base, "empty")
	if err := os.WriteFile(empty, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", empty, base, filepath.Join(base, "missing"), keyfile} {
		if err := backupCommand(append(args, name)); err == nil || strings.Contains(err.Error(), strings.TrimSpace(string(key))) {
			t.Fatal("invalid recipients accepted or private material exposed")
		}
		if _, err := os.Lstat(out); !os.IsNotExist(err) {
			t.Fatal("published output without encryption")
		}
	}
	if err = backupCommand(append(args, recipient)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	restored := filepath.Join(base, "restored")
	restore := []string{"--archive", out, "--sha256", fmt.Sprintf("%x", sha256.Sum256(data)), "--out", restored, "--age-identity"}
	if err = recoverCommand(append(restore, recipient)); err == nil {
		t.Fatal("used public key to decrypt")
	}
	if err = recoverCommand(append(restore, keyfile)); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(restored, "test.txt")); err != nil || string(got) != "sample" {
		t.Fatal(err)
	}
}

func TestBackupCheckVerifiesAgeAndStoredData(t *testing.T) {
	data := []byte("exactly what was stored")
	file := filepath.Join(t.TempDir(), "sealed.age")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 13, 2, 15, 0, 0, time.UTC)
	args := []string{"--archive", file, "--sha256", fmt.Sprintf("%x", sha256.Sum256(data)), "--captured-at", "2026-12-12T20:00:00-05:00", "--max-age", "75m"}
	checkAt := func(args []string, at time.Time) error {
		return backupCheck(args, func() time.Time { return at })
	}
	point := now.Add(-75 * time.Minute)
	for _, limit := range []time.Duration{75 * time.Minute, 2 * time.Hour, 4 * time.Hour} {
		check := append(args[:len(args)-1:len(args)-1], limit.String())
		if err := checkAt(check, point.Add(limit)); err != nil {
			t.Fatalf("at %s: %v", limit, err)
		}
		if err := checkAt(check, point.Add(limit+time.Nanosecond)); err == nil || !strings.Contains(err.Error(), "overdue") {
			t.Fatalf("past %s: %v", limit, err)
		}
	}
	for _, c := range []struct {
		delta time.Duration
		want  string
	}{{time.Second, "overdue"}, {-2 * time.Hour, "valid past"}} {
		if err := checkAt(args, now.Add(c.delta)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatal(c, err)
		}
	}
	for _, bad := range []string{"invalid", "0m", "-1s"} {
		if err := checkAt(append(args[:len(args)-1:len(args)-1], bad), now); err == nil {
			t.Fatal("accepted invalid age", bad)
		}
	}
	for _, stamp := range []string{"2026-12-13T01:00:00Z", "2026-12-13T01:00:00.000000001+00:00"} {
		candidate := append([]string(nil), args...)
		candidate[5] = stamp
		if err := checkAt(candidate, now); err != nil {
			t.Fatal(stamp, err)
		}
	}
	for _, stamp := range []string{
		"2026-12-13T01:00:00", "2026-12-14T01:00:00+24:00", "2026-12-13T02:00:00+00:60",
		"2026-12-13T1:00:00Z", "2026-12-13T01:00:00,5Z",
	} {
		candidate := append([]string(nil), args...)
		candidate[5] = stamp
		if err := checkAt(candidate, now); err == nil || !strings.Contains(err.Error(), "valid past") {
			t.Errorf("accepted invalid recovery point %q: %v", stamp, err)
		}
	}
	// Reading the entire vault may take longer than the time left on the policy.
	for _, tc := range []struct {
		finish time.Time
		want   string
	}{
		{now, ""},
		{now.Add(time.Nanosecond), "overdue"},
		{point.Add(-time.Nanosecond), "valid past"},
	} {
		at := now.Add(-time.Nanosecond)
		err := backupCheck(args, func() time.Time {
			read := at
			at = tc.finish
			return read
		})
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("verification finished at %s, expected %q, got %v", tc.finish, tc.want, err)
		}
	}
	if err := os.WriteFile(file, []byte("different"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkAt(args, now); err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := checkAt(args, now); err == nil || !strings.Contains(err.Error(), "backup check failed") {
		t.Fatal("accepted missing archive")
	}
}
