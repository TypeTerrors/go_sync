package downloads

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
	"github.com/TypeTerrors/go_sync/internal/servers"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"golang.org/x/time/rate"
)

func testConfig(t *testing.T) Config {
	t.Helper()
	budget, err := servers.NewTransferBudget(2, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	return Config{StateDir: filepath.Join(dir, "state"), Folder: filepath.Join(dir, "inbox"), Device: dm.Peer{ID: fingerprint([]byte(dir)), Name: "Laptop", Mode: "automatic", Online: true}, Budget: budget, Fanout: 2, NoDHT: true}
}

func openTest(t *testing.T, cfg Config) *Manager {
	t.Helper()
	m, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	return m
}

func addTest(t *testing.T, m *Manager, input string) string {
	t.Helper()
	id, err := m.Action(t.Context(), dm.Request{Action: "add", Source: input})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func waitJob(t *testing.T, m *Manager, id string, condition func(dm.Job) bool) dm.Job {
	t.Helper()
	var last dm.Job
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); {
		if j := m.lookup(id); j != nil {
			last = j.snapshot()
			if condition(last) {
				return last
			}
			if last.State == dm.Failed {
				t.Fatalf("job %s failed: %s", id, last.Error)
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out on %s: %+v", id, last)
	return last
}

func finished(j dm.Job) bool { return j.State == dm.Complete }

func checkFile(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("file %s mismatch: %v, %d vs %d bytes", path, err, len(got), len(want))
	}
}

func TestDirectFileInputs(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	file := filepath.Join(root, "my notes.txt")
	want := []byte("notes")
	if err := os.WriteFile(file, want, 0600); err != nil {
		t.Fatal(err)
	}
	m := openTest(t, testConfig(t))
	for _, name := range []string{"~/my notes.txt", (&url.URL{Scheme: "file", Path: file}).String()} {
		j := waitJob(t, m, addTest(t, m, name), finished)
		checkFile(t, j.Path, want)
	}
	for _, invalid := range []string{"file://other/tmp/a", "https://bad%zz/private", "magnet:?dn=missing"} {
		if _, err := m.Action(t.Context(), dm.Request{Action: "add", Source: invalid}); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
}

func TestUnknownLengthCollisionAndEmpty(t *testing.T) {
	data := bytes.Repeat([]byte("stream-"), 400000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", "attachment; filename=test.bin")
		w.(http.Flusher).Flush()
		if r.URL.Path != "/empty" {
			w.Write(data)
		}
	}))
	defer srv.Close()
	m := openTest(t, testConfig(t))
	j := waitJob(t, m, addTest(t, m, srv.URL+"/source"), finished)
	checkFile(t, j.Path, data)
	empty := waitJob(t, m, addTest(t, m, srv.URL+"/empty"), finished)
	if j.Path == empty.Path || j.Digest != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Fatal("collision or digest error")
	}
	checkFile(t, empty.Path, nil)
	checkFile(t, j.Path, data)
}

func TestReopenResumesOnlySameResource(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(fmt.Sprintf("changed=%t", changed), func(t *testing.T) {
			cfg := testConfig(t)
			a := bytes.Repeat([]byte("a"), 3*dm.ChunkSize+73)
			b := bytes.Repeat([]byte("b"), len(a))
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("ETag", `"first"`)
				if requests.Add(1) == 1 {
					w.Header().Set("Content-Length", fmt.Sprint(len(a)))
					w.Write(a[:dm.ChunkSize])
					w.(http.Flusher).Flush()
					<-r.Context().Done()
					return
				}
				if r.Header.Get("Range") != "bytes=1048576-" || r.Header.Get("If-Range") != `"first"` {
					t.Errorf("bad resume headers %v", r.Header)
				}
				if changed {
					w.Header().Set("ETag", `"second"`)
					w.Write(b)
					return
				}
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", dm.ChunkSize, len(a)-1, len(a)))
				w.Header().Set("Content-Length", fmt.Sprint(len(a)-dm.ChunkSize))
				w.WriteHeader(http.StatusPartialContent)
				w.Write(a[dm.ChunkSize:])
			}))
			t.Cleanup(srv.Close)
			m := openTest(t, cfg)
			id := addTest(t, m, srv.URL+"/book")
			waitJob(t, m, id, func(j dm.Job) bool { return j.Device(cfg.Device.ID).Bytes == dm.ChunkSize })
			if _, err := m.Action(t.Context(), dm.Request{Action: "pause", ID: id}); err != nil {
				t.Fatal(err)
			}
			m.Close()
			m = openTest(t, cfg)
			if m.lookup(id).snapshot().State != dm.Paused {
				t.Fatal("pause did not survive restart")
			}
			if _, err := m.Action(t.Context(), dm.Request{Action: "resume", ID: id}); err != nil {
				t.Fatal(err)
			}
			j := waitJob(t, m, id, finished)
			if changed {
				checkFile(t, j.Path, b)
			} else {
				checkFile(t, j.Path, a)
			}
		})
	}
}

func seedAlbum(t *testing.T, slow bool) (string, map[string][]byte, int64) {
	t.Helper()
	root := t.TempDir()
	album := filepath.Join(root, "Album")
	if err := os.MkdirAll(filepath.Join(album, "disc"), 0700); err != nil {
		t.Fatal(err)
	}
	data := map[string][]byte{"a.txt": bytes.Repeat([]byte("album"), 200001), "disc/b.bin": bytes.Repeat([]byte("disc"), 330001), "disc/empty": {}}
	for name, b := range data {
		if err := os.WriteFile(filepath.Join(album, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	input, total := seedPath(t, album, slow)
	return input, data, total
}

func seedPath(t *testing.T, path string, slow bool) (string, int64) {
	t.Helper()
	info := metainfo.Info{PieceLength: 256 << 10}
	if err := info.BuildFromFilePath(path); err != nil {
		t.Fatal(err)
	}
	raw, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	mi := metainfo.MetaInfo{InfoBytes: raw}
	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir = filepath.Dir(path)
	cfg.ListenHost = func(string) string { return "127.0.0.1" }
	cfg.ListenPort = 0
	cfg.NoDHT = true
	cfg.DisableTrackers = true
	cfg.DisableIPv6 = true
	cfg.DisableUTP = true
	cfg.NoDefaultPortForwarding = true
	cfg.Seed = true
	if slow {
		cfg.UploadRateLimiter = rate.NewLimiter(512<<10, 128<<10)
	}
	client, err := torrent.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	seed, err := client.AddTorrent(&mi)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := seed.VerifyDataContext(ctx); err != nil {
		t.Fatal(err)
	}
	if seed.BytesCompleted() != info.TotalLength() {
		t.Fatal("fixture seed incomplete")
	}
	// No dn or file metadata supplied. The test must retrieve it from a peer.
	input := "magnet:?xt=urn:btih:" + mi.HashInfoBytes().HexString() + "&x.pe=" + url.QueryEscape(client.ListenAddrs()[0].String())
	return input, info.TotalLength()
}

func TestUnexpectedSearchZIPNeedsApprovalAfterRestart(t *testing.T) {
	// Local-only seeder, no trackers or public swarm. Give a real ZIP a
	// misleading display name without changing the verified info dictionary.
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	w, err := z.Create("readme.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte("synthetic fixture")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "Example.ZiP")
	if err = os.WriteFile(source, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	input, total := seedPath(t, source, false)
	cfg := testConfig(t)
	m := openTest(t, cfg)
	add := func(title string) string {
		t.Helper()
		id, err := m.Action(t.Context(), dm.Request{Action: "add", Source: input + "&dn=" + title, CheckZIP: true})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	check := func(id string) {
		t.Helper()
		j := waitJob(t, m, id, func(j dm.Job) bool { return j.State == dm.Paused })
		if !j.ReviewZIP || j.Name != filepath.Base(source) || j.Total != total ||
			j.SwarmBytes != 0 || j.Device(cfg.Device.ID).Bytes != 0 || j.Path != "" {
			t.Fatalf("unsafe review state: %+v", j)
		}
		saved, err := m.load(id)
		if err != nil {
			t.Fatal(err)
		}
		if len(saved.rec.Signature) != 0 || !saved.rec.ReviewZIP || !saved.rec.CheckZIP {
			t.Fatal("saved job signed or approval requirement lost")
		}
		if _, err := os.Stat(filepath.Join(saved.rec.Folder, saved.rec.Stage)); !os.IsNotExist(err) {
			t.Fatal("payload storage opened before review")
		}
		if _, err := m.Action(t.Context(), dm.Request{Action: "resume", ID: id}); err == nil {
			t.Fatal("ordinary resume approved an unexpected archive")
		}
	}
	first := add("Orbit")
	check(first)
	m.Close()
	m = openTest(t, cfg)
	check(first)
	if duplicate := add("Another"); duplicate != first {
		t.Fatal("new label bypassed pending review")
	}
	if _, err := m.Action(t.Context(), dm.Request{Action: "resume", ID: first, Confirm: true}); err != nil {
		t.Fatal(err)
	}
	done := waitJob(t, m, first, finished)
	checkFile(t, done.Path, data.Bytes())
	second := add("Another")
	if second == first {
		t.Fatal("a fresh job reused the approved ID")
	}
	check(second)
	if _, err := m.Action(t.Context(), dm.Request{Action: "cancel", ID: second}); err != nil {
		t.Fatal(err)
	}
	// A deliberate direct input remains possible even for the same hash.
	again := waitJob(t, m, addTest(t, m, input), finished)
	checkFile(t, again.Path, data.Bytes())
	checkFile(t, done.Path, data.Bytes())
}

func TestMagnetMetadataAndMultiFile(t *testing.T) {
	input, data, total := seedAlbum(t, false)
	m := openTest(t, testConfig(t))
	j := waitJob(t, m, addTest(t, m, input), finished)
	if j.Name != "Album" || len(j.Files) != len(data) || j.Total != total || len(j.InfoHash) != 40 {
		t.Fatalf("wrong metadata: %+v", j)
	}
	for name, b := range data {
		checkFile(t, filepath.Join(j.Path, name), b)
	}
}

func TestMagnetPauseAndResume(t *testing.T) {
	input, data, total := seedAlbum(t, true)
	cfg := testConfig(t)
	m := openTest(t, cfg)
	id := addTest(t, m, input)
	waitJob(t, m, id, func(j dm.Job) bool { return j.Total == total && j.Device(cfg.Device.ID).Bytes > 0 })
	if _, err := m.Action(t.Context(), dm.Request{Action: "pause", ID: id}); err != nil {
		t.Fatal(err)
	}
	j := m.lookup(id)
	s := j.snapshot()
	if s.State != dm.Paused || len(s.Files) != 3 || s.Device(cfg.Device.ID).Bytes >= total {
		t.Fatal("missing partial file list")
	}
	spec, err := torrent.TorrentSpecFromMagnetUri(input)
	if err != nil {
		t.Fatal(err)
	}
	j.useCachedInfo(spec)
	if len(spec.InfoBytes) == 0 {
		t.Fatal("no cached metadata")
	}
	m.Close()
	m = openTest(t, cfg)
	if restored := m.lookup(id).snapshot(); restored.State != dm.Paused || restored.Device(cfg.Device.ID).Bytes != s.Device(cfg.Device.ID).Bytes {
		t.Fatal("restart did not preserve paused progress")
	}
	if _, err = m.Action(t.Context(), dm.Request{Action: "resume", ID: id}); err != nil {
		t.Fatal(err)
	}
	result := waitJob(t, m, id, finished)
	for name, b := range data {
		checkFile(t, filepath.Join(result.Path, name), b)
	}
	if _, err = os.Stat(j.infoPath()); !os.IsNotExist(err) {
		t.Fatal("temporary metadata retained after completion")
	}
}

func TestManifestConfinement(t *testing.T) {
	for _, name := range []string{"../../base", "dir/../escape", "/absolute", "one\\two", "x:y", "nul.txt", "./", "test\n.txt"} {
		h := manifest{Kind: "Magnet", Generation: 1, Origin: strings.Repeat("e", 32), Key: make([]byte, 32), Name: "bundle", Files: []dm.File{{Name: name}}}
		if h.validate() == nil {
			t.Errorf("accepted unsafe path %q", name)
		}
	}
}
