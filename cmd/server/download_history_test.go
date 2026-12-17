//go:build darwin || linux

package main

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/TypeTerrors/go_sync/internal/downloads"
	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/statefile"
)

func TestDownloadHistoryStaysWithinSavedGroup(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	dir, err := peerprofile.Dir()
	if err != nil {
		t.Fatal(err)
	}
	var sequence int
	type fixture struct {
		p  downloadProfile
		id string
	}
	save := func(name, mode string, key byte) fixture {
		t.Helper()
		sequence++
		f := fixture{downloadProfile(filepath.Join(dir, name)), fmt.Sprintf("%032x", sequence)}
		if mode == "invitation" {
			if err := statefile.WriteBytes(f.p.path("group/identity/ca.pem"), []byte{key}); err != nil {
				t.Fatal(err)
			}
		} else {
			lan := &lanSettings{Mode: mode}
			if mode != "open" {
				lan.Key = bytes.Repeat([]byte{key}, 32)
			}
			if err := statefile.Write(f.p.path("group/lan.json"), lan); err != nil {
				t.Fatal(err)
			}
		}
		if err := statefile.Write(f.p.path("host-options.json"), map[string]string{"folder": filepath.Join(home, name)}); err != nil {
			t.Fatal(err)
		}
		if err := statefile.Write(f.p.path("state/downloads/forgotten.json"), downloads.PriorJobs{f.id: true}); err != nil {
			t.Fatal(err)
		}
		return f
	}
	check := func(active fixture, same ...fixture) {
		t.Helper()
		want := downloads.PriorJobs{}
		for _, other := range same {
			want[other.id] = true
		}
		got, err := (downloadOptions{profile: active.p}).priorJobs()
		if err != nil || !maps.Equal(got, want) {
			t.Fatalf("slot %s: got %v, want %v, err %v", filepath.Base(string(active.p)), got, want, err)
		}
	}
	a := save("cascade", "yolo", 1)
	b := save("profile-1", "yolo", 1)
	c := save("profile-2", "yolo", 1)
	other := save("profile-3", "yolo", 2)
	named := save("profile-4", "named", 1)
	pair := save("profile-5", "named", 1)
	open := save("profile-6", "open", 0)
	openPair := save("profile-7", "open", 0)
	invited := save("profile-8", "invitation", 1)
	sameCA := save("profile-9", "invitation", 1)
	differentCA := save("profile-10", "invitation", 2)
	custom := save("profile-custom", "yolo", 1)
	separate := save("nested/profile-1", "yolo", 1)
	check(a, b, c)
	check(b, a, c)
	check(other)
	check(named, pair)
	check(open, openPair)
	check(invited, sameCA)
	check(differentCA)
	check(custom)
	check(separate)
	joining := downloadOptions{profile: open.p, networkKey: bytes.Repeat([]byte{1}, 32)}
	if prior, err := joining.priorJobs(); err != nil || !maps.Equal(prior, downloads.PriorJobs{named.id: true, pair.id: true}) {
		t.Fatal("used an outdated network during the first private startup", prior, err)
	}
	sender := downloadOptions{profile: a.p, sendOnly: true}
	if prior, err := sender.priorJobs(); err != nil || len(prior) != 0 {
		t.Fatal("a send-only profile read previous copies", err)
	}

	// A redirected slot, group, state directory or record must not supply
	// evidence. Use real data behind each symlink so following it would fail.
	if err := os.Symlink(string(custom.p), filepath.Join(dir, "profile-11")); err != nil {
		t.Fatal(err)
	}
	for i, element := range []string{"group", "group/lan.json", "state", "state/downloads", "state/downloads/forgotten.json", "host-options.json"} {
		f := save(fmt.Sprintf("profile-%d", 20+i), "yolo", 1)
		path := f.p.path(element)
		if err := os.Rename(path, path+".original"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Base(path)+".original", path); err != nil {
			t.Fatal(err)
		}
	}
	check(a, b, c)
}
