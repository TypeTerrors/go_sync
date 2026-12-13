package downloads

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/statefile"
)

// Use the actual /tmp -> /private/tmp system alias on macOS. Exercise the
// same preflight and restart path with an unclean spelling on other hosts.
func restartInbox(t *testing.T) (Config, string) {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "gosync-inbox-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	cfg := testConfig(t)
	cfg.Folder = root + "/./inbox"
	if runtime.GOOS == "darwin" {
		cfg.Folder = root + "/inbox"
	}
	want, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	return cfg, filepath.Join(want, "inbox")
}

func blockBeforeFetch(t *testing.T, cfg Config, url string) record {
	t.Helper()
	m := openTest(t, cfg)
	id, err := m.Action(t.Context(), dm.Request{
		Action: "add", Source: url,
		Destinations: map[string]dm.Choice{
			fingerprint([]byte("offline")): {ID: fingerprint([]byte("revoked")), Revision: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, m, id, func(j dm.Job) bool { return j.State == dm.NeedsDestination })
	j := m.lookup(id)
	m.Close()
	return j.rec
}

func TestBlockedInboxRestart(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "new"
		if legacy {
			name = "legacy"
		}
		t.Run(name, func(t *testing.T) {
			var gets atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				gets.Add(1)
				w.Write([]byte("one copy"))
			}))
			defer server.Close()
			cfg, want := restartInbox(t)
			r := blockBeforeFetch(t, cfg, server.URL+"/test.bin")
			id := fingerprint(r.Header.Key)
			if legacy {
				// Older versions saved the unchecked default alongside the
				// checked path if the destination was denied before pinning.
				r.Assigned.Folder = cfg.Folder
				if err := statefile.Write(filepath.Join(cfg.StateDir, id+".json"), r); err != nil {
					t.Fatal(err)
				}
			} else if r.Folder != want || r.Assigned.Folder != want {
				t.Fatalf("inconsistent new record: %q / %q, want %q", r.Folder, r.Assigned.Folder, want)
			}
			m := openTest(t, cfg)
			if j := m.lookup(id).snapshot(); j.State != dm.NeedsDestination || j.Folder != want || gets.Load() != 0 {
				t.Fatalf("blocked submission was changed or fetched: %+v, requests %d", j, gets.Load())
			}
			if _, err := os.Stat(want); !os.IsNotExist(err) {
				t.Fatalf("inbox created before correction: %v", err)
			}
			next, err := m.Action(t.Context(), dm.Request{Action: "reroute", ID: id})
			if err != nil || next == id {
				t.Fatal(next, err)
			}
			j := waitJob(t, m, next, finished)
			if j.Path != filepath.Join(want, "test.bin") || gets.Load() != 1 {
				t.Fatal(j, gets.Load())
			}
			checkFile(t, j.Path, []byte("one copy"))
			pinned := m.current().Inbox
			if pinned.Volume == (diskID{}) || pinned.Folder != want {
				t.Fatal("lost inbox pin", pinned)
			}
			m.Close()
			cfg.ResetFolder = true
			m = openTest(t, cfg)
			if m.current().Inbox != pinned || m.lookup(id).snapshot().State != dm.Canceled || gets.Load() != 1 {
				t.Fatal("restart dropped the pin or replayed the original job")
			}
			if err := os.Rename(want, want+"-old"); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(want, 0700); err != nil {
				t.Fatal(err)
			}
			if _, err := m.inbox(pinned, 0); !storageError(err) {
				t.Fatal("accepted replacement directory", err)
			}
		})
	}
}

func TestBlockedInboxRejectsInconsistentState(t *testing.T) {
	cfg, want := restartInbox(t)
	original := blockBeforeFetch(t, cfg, "http://127.0.0.1:1/not-requested")
	path := filepath.Join(cfg.StateDir, fingerprint(original.Header.Key)+".json")
	if err := os.Mkdir(want, 0700); err != nil {
		t.Fatal(err)
	}
	link := want + "-link"
	if err := os.Symlink(want, link); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*record){
		"different":     func(r *record) { r.Assigned.Folder = want + "-other" },
		"symlink":       func(r *record) { r.Assigned.Folder = link },
		"swapped link":  func(r *record) { r.Folder = link; r.Assigned.Folder = link + "/." },
		"published":     func(r *record) { r.State = dm.Complete },
		"receiver":      func(r *record) { r.Key = nil },
		"parent":        func(r *record) { r.Assigned.Folder = want + "/../inbox" },
		"private state": func(r *record) { r.Folder = cfg.StateDir; r.Assigned.Folder = cfg.StateDir + "/." },
		"staging":       func(r *record) { r.Folder = want + "/.gosync-local-part"; r.Assigned.Folder = r.Folder + "/." },
		"local choice":  func(r *record) { r.Assigned.Label = "Local folder" },
		"named":         func(r *record) { r.Assigned.ID = fingerprint([]byte("named")); r.Assigned.Revision = 1 },
		"pinned":        func(r *record) { r.Assigned.Volume = diskID{Device: 1, Inode: 2} },
		"reverse":       func(r *record) { r.Assigned.Folder, r.Folder = want, cfg.Folder },
	} {
		t.Run(name, func(t *testing.T) {
			r := original
			r.Assigned.Folder = cfg.Folder
			mutate(&r)
			if err := statefile.Write(path, r); err != nil {
				t.Fatal(err)
			}
			m, err := Open(t.Context(), cfg)
			if err == nil {
				m.Close()
				t.Fatal("loaded inconsistent saved destination")
			}
			if !strings.Contains(err.Error(), "inconsistent saved destination") {
				t.Fatal(err)
			}
		})
	}
}

func TestSystemInboxSpellings(t *testing.T) {
	for _, tc := range []struct{ goos, input, want string }{
		{"darwin", "/tmp/account/inbox", "/private/tmp/account/inbox"},
		{"darwin", "/var/folders/demo", "/private/var/folders/demo"},
		{"darwin", "/private/tmp/inbox", "/private/tmp/inbox"},
		{"darwin", "/tmp-other/inbox", "/tmp-other/inbox"},
		{"darwin", "/variant/inbox", "/variant/inbox"},
		{"linux", "/tmp/inbox", "/tmp/inbox"},
		{"linux", "/var/inbox", "/var/inbox"},
		{"darwin", "/tmp/old/../inbox", ""},
		{"darwin", "/tmp/.gosync-local-test/inbox", ""},
		{"darwin", "tmp/inbox", ""},
	} {
		got, err := folderSpelling(tc.input, tc.goos)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("%s %q: got %q, %v, want %q", tc.goos, tc.input, got, err, tc.want)
		}
	}
}
