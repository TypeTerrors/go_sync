//go:build linux || darwin

package control

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	sessions "github.com/TypeTerrors/go_sync/internal/sessionmodel"
)

type fakeController struct {
	mu       sync.Mutex
	protocol int
	last     string
	folder   string
	canceled int
}

func (f *fakeController) Snapshot() sessions.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return sessions.Snapshot{Protocol: f.protocol, PID: os.Getpid()}
}
func (f *fakeController) Create(_ context.Context, r sessions.CreateRequest) (sessions.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.folder = r.Folder
	return sessions.Session{ID: "created", Folder: r.Folder}, nil
}
func (f *fakeController) Accept(_ context.Context, id, folder string) (sessions.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.folder = folder
	return sessions.Session{ID: id, Folder: folder}, nil
}
func (f *fakeController) Finish(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.last = id
	return errors.New("waiting for receivers")
}
func (f *fakeController) Cancel(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.canceled++
	return nil
}
func (f *fakeController) Resume(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.last = id
	return nil
}
func (f *fakeController) AddPeer(_ context.Context, address string) (sessions.Peer, error) {
	return sessions.Peer{ID: "peer", Address: address}, nil
}

func fixture(t *testing.T) (*Endpoint, *Client, *fakeController, *Server) {
	t.Helper()
	endpoint, err := Listen(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { endpoint.Close() })
	f := &fakeController{protocol: sessions.Protocol}
	server := Serve(endpoint.Listener, f, nil)
	t.Cleanup(func() { server.Close() })
	client := NewClient(endpoint.path)
	t.Cleanup(client.Close)
	return endpoint, client, f, server
}

func TestLocalCommandsAndDetach(t *testing.T) {
	_, c, f, s := fixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if snap, err := c.Snapshot(ctx); err != nil || snap.PID != os.Getpid() {
		t.Fatal(snap, err)
	}
	if job, err := c.Create(ctx, sessions.CreateRequest{Folder: "/picked"}); err != nil || job.Folder != "/picked" {
		t.Fatal(job, err)
	}
	if job, err := c.Accept(ctx, "incoming", "/received"); err != nil || job.ID != "incoming" {
		t.Fatal(job, err)
	}
	if peer, err := c.AddPeer(ctx, "localhost:1234"); err != nil || peer.Address != "localhost:1234" {
		t.Fatal(peer, err)
	}
	if err := c.Finish(ctx, "incoming"); err == nil || !strings.Contains(err.Error(), "waiting") {
		t.Fatal(err)
	}
	if err := c.Resume(ctx, "incoming"); err != nil {
		t.Fatal(err)
	}
	if err := c.Permanent(ctx, false); err == nil {
		t.Fatal("unsupported action succeeded")
	}
	c.Close()
	s.Close()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.canceled != 0 {
		t.Fatal("detaching canceled a daemon job")
	}
}

func TestPrivateOwnershipAndCanonicalPath(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(state, alias); err != nil {
		t.Fatal(err)
	}
	e, err := Listen(state)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if SocketPath(alias) != e.path {
		t.Fatal("symlink bypassed daemon ownership")
	}
	if other, err := Listen(alias); err == nil {
		other.Close()
		t.Fatal("duplicate controller owns same state")
	}
	for _, path := range []string{filepath.Dir(e.path), e.path, e.path + ".lock"} {
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0077 != 0 {
			t.Fatal("control path is not private", path)
		}
	}
	e.Close()
	reopened, err := Listen(alias)
	if err != nil {
		t.Fatal("could not recover after daemon exit", err)
	}
	reopened.Close()
}

func TestRecoverStaleSocketButNeverReplaceOtherFiles(t *testing.T) {
	state := t.TempDir()
	path := SocketPath(state)
	// Establish the private runtime directory through the same production path.
	e, err := Listen(state)
	if err != nil {
		t.Fatal(err)
	}
	e.Close()
	stale, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	stale.SetUnlinkOnClose(false)
	stale.Close()
	e, err = Listen(state)
	if err != nil {
		t.Fatal("stale socket recovery", err)
	}
	e.Close()
	if err = os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(path) })
	if other, err := Listen(state); err == nil {
		other.Close()
		t.Fatal("replaced a non-socket file")
	}
	if data, _ := os.ReadFile(path); string(data) != "keep" {
		t.Fatal("changed unrelated file")
	}
}

func TestSocketPathStableBeforeStateCreationViaAlias(t *testing.T) {
	// The launcher prepares a client before the host creates any state.
	// Model /tmp -> /private/tmp on Linux too. A long path must use the
	// same hashed socket from either spelling, even across the size cutoff.
	root, err := os.MkdirTemp("/tmp", "gsa-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	physical := filepath.Join(root, "physical-location")
	if err := os.Mkdir(physical, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "a")
	if err := os.Symlink(physical, alias); err != nil {
		t.Fatal(err)
	}
	for _, profile := range []string{"short", strings.Repeat("a", 42), strings.Repeat("b", 112)} {
		state := filepath.Join(alias, profile, "state")
		client := SocketPath(state)
		if _, err := os.Stat(filepath.Dir(state)); !os.IsNotExist(err) {
			t.Fatalf("looking up the socket created profile state: %v", err)
		}
		if err := os.MkdirAll(state, 0700); err != nil {
			t.Fatal(err)
		}
		host := SocketPath(filepath.Join(physical, profile, "state"))
		if client != host || SocketPath(state) != host {
			t.Errorf("launcher socket %q differs from host socket %q", client, host)
		}
	}
}

func TestSocketPathWorksInMinimalContainersAndLongMacPaths(t *testing.T) {
	// macOS's default temp root itself is long enough to need the fallback.
	// Use an explicitly short fixture for this part and resolve /tmp's alias.
	state, err := os.MkdirTemp("/tmp", "gsc-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(state) })
	state, err = filepath.EvalSymlinks(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(state, 0755); err != nil {
		t.Fatal(err)
	}
	if SocketPath(state) != filepath.Join(state, "control", "daemon.sock") {
		t.Fatal("short state path requires a separate runtime directory")
	}
	e, err := Listen(state)
	if err != nil {
		t.Fatal(err)
	}
	e.Close()
	long := filepath.Join(t.TempDir(), strings.Repeat("long-state-", 20))
	if err := os.MkdirAll(long, 0700); err != nil {
		t.Fatal(err)
	}
	if len(SocketPath(long)) > 100 {
		t.Fatal("socket exceeds macOS address limit")
	}
	e, err = Listen(long)
	if err != nil {
		t.Fatal(err)
	}
	e.Close()
	directory := filepath.Dir(SocketPath(state))
	if err := os.Chmod(directory, 0777); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(directory, 0700)
	if e, err = Listen(state); err == nil {
		e.Close()
		t.Fatal("accepted replaceable socket directory")
	}
}

func TestLocalRequestValidation(t *testing.T) {
	_, c, f, _ := fixture(t)
	for _, tc := range []struct {
		method, path, kind, body string
		code                     int
	}{
		{"POST", "/v1/snapshot", "application/json", "{}", 405},
		{"GET", "/v1/action", "application/json", "{}", 405},
		{"POST", "/v1/action", "text/plain", `{"action":"cancel"}`, 415},
		{"POST", "/v1/action", "application/json", `{"action":"cancel","extra":true}`, 400},
		{"POST", "/v1/action", "application/json", `{"action":"cancel"}{}`, 400},
		{"POST", "/v1/action", "application/json", `{"action":"unknown"}`, 400},
		{"POST", "/v1/action", "application/json", `{"action":"cancel","id":"` + strings.Repeat("x", 65<<10) + `"}`, 400},
	} {
		req, _ := http.NewRequest(tc.method, "http://gosync"+tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", tc.kind)
		resp, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.code {
			t.Fatal(tc.path, resp.StatusCode, tc.code)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.canceled != 0 {
		t.Fatal("invalid request reached controller")
	}
}

func TestProtocolMismatchAndMissingDaemon(t *testing.T) {
	_, c, f, s := fixture(t)
	f.mu.Lock()
	f.protocol++
	f.mu.Unlock()
	if _, err := c.Snapshot(context.Background()); err == nil {
		t.Fatal("accepted incompatible protocol")
	}
	s.Close()
	c.Close()
	if _, err := c.Snapshot(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestClosingEndpointDoesNotRemoveReplacementSocket(t *testing.T) {
	e, err := Listen(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err = os.Remove(e.path); err != nil {
		t.Fatal(err)
	}
	replacement, err := net.Listen("unix", e.path)
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	info, err := os.Lstat(e.path)
	if err != nil {
		t.Fatal(err)
	}
	e.Close()
	after, err := os.Lstat(e.path)
	if err != nil || !os.SameFile(info, after) {
		t.Fatal("removed another listener's socket", err)
	}
}

func TestPermanentControlIsIndependent(t *testing.T) {
	e, err := Listen(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	f := &fakeController{protocol: sessions.Protocol}
	var mu sync.Mutex
	running := true
	s := Serve(e.Listener, f, func(_ context.Context, enabled bool) error {
		mu.Lock()
		defer mu.Unlock()
		running = enabled
		return nil
	})
	defer s.Close()
	c := NewClient(e.path)
	defer c.Close()
	for _, enabled := range []bool{false, true} {
		if err = c.Permanent(context.Background(), enabled); err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		got := running
		mu.Unlock()
		if got != enabled {
			t.Fatal("wrong job state")
		}
		if _, err = c.Snapshot(context.Background()); err != nil {
			t.Fatal("stopping permanent job stopped IPC", err)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.canceled != 0 {
		t.Fatal("permanent control canceled a session")
	}
}

func TestActivityWaitsForFinalCheckpoints(t *testing.T) {
	endpoint, err := Listen(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer endpoint.Close()
	c := NewClient(endpoint.path)
	defer c.Close()
	// Model the gap between closing the local API and finishing all writes.
	if err := endpoint.Listener.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 125*time.Millisecond)
	defer cancel()
	if _, err := c.Activity(ctx); !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrUnavailable) {
		t.Fatalf("reported a stopped host before it finished: %v", err)
	}
	// A dead process no longer holds its lock. Its stale socket must not
	// prevent a new start or make a status probe wait for a live host.
	if err := endpoint.lock.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if _, err := c.Activity(ctx); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("stale endpoint: %v", err)
	}
}
