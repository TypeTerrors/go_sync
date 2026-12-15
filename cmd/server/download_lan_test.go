//go:build darwin || linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	dm "github.com/TypeTerrors/go_sync/internal/downloadmodel"
)

// Opt in because this advertises real mDNS services on the local network.
// Each host is an independent binary with its own identity and storage.
func TestDownloadsLAN(t *testing.T) {
	testDownloadsLAN(t, "invited")
}

func TestDownloadsAutomaticLAN(t *testing.T) {
	for _, mode := range []string{"open", "named"} {
		t.Run(mode, func(t *testing.T) { testDownloadsLAN(t, mode) })
	}
}

func testDownloadsLAN(t *testing.T, mode string) {
	if os.Getenv("GOSYNC_TEST_MDNS") != "1" {
		t.Skip("set GOSYNC_TEST_MDNS=1 on a multicast-capable LAN")
	}
	if mode != "invited" && os.Getenv("GOSYNC_PRIVATE_LAN") != "1" {
		t.Skip("automatic discovery tests require docs/demo/isolated.sh")
	}
	// Keep Unix socket paths short, including on macOS.
	root, err := os.MkdirTemp("/tmp", "gs-lan-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	exe := filepath.Join(root, "gosync")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-tags=gosynclab", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	alternate := exe
	if mode != "invited" {
		alternate = filepath.Join(root, "gosync-other-build")
		if out, err := exec.CommandContext(t.Context(), "go", "build", "-tags=gosynclab", "-ldflags", "-X github.com/TypeTerrors/go_sync/internal/version.Tag=v0.0.0-compat-test", "-o", alternate, ".").CombinedOutput(); err != nil {
			t.Fatalf("alternate build: %v\n%s", err, out)
		}
		if out, err := exec.CommandContext(t.Context(), alternate, "--version").Output(); err != nil || !bytes.Contains(out, []byte("v0.0.0-compat-test")) {
			t.Fatalf("expected alternate version: %s %v", out, err)
		}
	}
	const count = 10
	var profiles [count]downloadProfile
	var stop [count]func()
	start := func(i int) {
		profile := string(profiles[i])
		binary := exe
		if i%2 != 0 {
			binary = alternate
		}
		cmd := exec.Command(binary, "downloads", "host", "--profile", profile,
			"--folder", filepath.Join(root, fmt.Sprintf("inbox-%d", i)), "--no-dht")
		cmd.Env = append(os.Environ(), "HOME="+profile)
		if mode == "invited" {
			cmd.Args = append(cmd.Args, "--name", fmt.Sprintf("Test-%d", i))
		}
		if mode == "named" && stop[i] == nil {
			cmd.Args = append(cmd.Args, "--network", "-")
			cmd.Stdin = bytes.NewBufferString("simulated lab network secret\n")
		}
		log := &bytes.Buffer{}
		cmd.Stdout, cmd.Stderr = log, log
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		stop[i] = sync.OnceFunc(func() {
			_ = cmd.Process.Signal(os.Interrupt)
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("host %d: %v\n%s", i, err, log)
				}
			case <-time.After(10 * time.Second):
				_ = cmd.Process.Kill()
				<-done
				t.Errorf("host %d did not exit", i)
			}
		})
		t.Cleanup(stop[i])
	}
	for i := range profiles {
		profiles[i] = downloadProfile(filepath.Join(root, fmt.Sprintf("p%d", i)))
		if i > 0 && mode == "invited" {
			invitation := filepath.Join(root, fmt.Sprintf("i%d", i))
			if err := downloadsCommand([]string{"invite", "--profile", string(profiles[0]), "--name", fmt.Sprintf("Test-%d", i), "--out", invitation}); err != nil {
				t.Fatal(err)
			}
			if err := downloadsCommand([]string{"join", "--profile", string(profiles[i]), "--identity", invitation}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := range profiles {
		start(i)
	}
	var devices [count]dm.Snapshot
	wait := func(stage string, skip int, ready func(dm.Snapshot) bool) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
		defer cancel()
		for i, p := range profiles {
			if i == skip {
				continue
			}
			c := p.client()
			defer c.Close()
			for {
				s, err := c.Downloads(ctx)
				if err == nil && ready(s) {
					devices[i] = s
					break
				}
				select {
				case <-ctx.Done():
					t.Fatalf("%s on host %d, %d peers, %d jobs: %v", stage, i, len(s.Peers), len(s.Jobs), err)
				case <-time.After(200 * time.Millisecond):
				}
			}
		}
		t.Log(stage)
	}
	wait("all ten hosts discovered the group", -1, func(s dm.Snapshot) bool {
		return len(s.Peers) == count-1 && !slices.ContainsFunc(s.Peers, func(p dm.Peer) bool { return !p.Online })
	})

	const prefix = 3 * dm.ChunkSize
	data := map[string][]byte{}
	for _, i := range []int{0, 5} {
		data[fmt.Sprintf("测试-%d.bin", i)] = bytes.Repeat([]byte{byte(i), 1, 2}, 3*dm.ChunkSize+1)
	}
	var hits atomic.Int32
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		b, ok := data[filepath.Base(r.URL.Path)]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(b)))
		_, _ = w.Write(b[:prefix])
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-gate:
			_, _ = w.Write(b[prefix:])
		}
	}))
	defer srv.Close()
	defer release()
	for _, i := range []int{0, 5} {
		c := profiles[i].client()
		_, err := c.Download(t.Context(), dm.Request{Action: "add", Source: fmt.Sprintf("%s/测试-%d.bin", srv.URL, i)})
		c.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	wait("both origins and every receiver verified three chunks before EOF", -1, func(s dm.Snapshot) bool {
		if len(s.Jobs) != 2 {
			return false
		}
		for _, j := range s.Jobs {
			if len(j.Progress) != count {
				return false
			}
			for _, p := range j.Progress {
				if p.Bytes != prefix {
					return false
				}
			}
		}
		return true
	})
	relay := -1
	for _, j := range devices[0].Jobs {
		for _, p := range j.Progress {
			for i, s := range devices {
				if i != 0 && i != 5 && s.Device.ID == p.Parent {
					relay = i
				}
			}
		}
	}
	if relay < 0 {
		t.Fatal("no intermediate relay in either tree")
	}
	t.Logf("stopping relay %d", relay)
	stop[relay]()
	release()
	complete := func(s dm.Snapshot) bool {
		return len(s.Jobs) == 2 && !slices.ContainsFunc(s.Jobs, func(j dm.Job) bool { return j.State != dm.Complete })
	}
	wait("nine remaining hosts finished without the relay", relay, complete)
	start(relay)
	wait("restarted relay caught up", -1, complete)
	for i, s := range devices {
		for _, j := range s.Jobs {
			b, err := os.ReadFile(j.Path)
			want, ok := data[j.Name]
			if err != nil || !ok || !bytes.Equal(b, want) || j.Digest != fmt.Sprintf("%x", sha256.Sum256(want)) {
				t.Fatalf("bad copy on host %d for %q: %v", i, j.Name, err)
			}
		}
	}
	if hits.Load() != 2 {
		t.Fatalf("%d upstream requests, expected two", hits.Load())
	}
	t.Log("verified all 20 copies with two upstream requests")
}
