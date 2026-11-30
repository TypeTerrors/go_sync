package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TypeTerrors/go_sync/conf"
	"github.com/TypeTerrors/go_sync/internal/servers"
	"google.golang.org/grpc/credentials/insecure"
)

func TestPermanentJobStopRestartRetainsDaemonAndOwnership(t *testing.T) {
	root := t.TempDir()
	folder, state := filepath.Join(root, "folder"), filepath.Join(root, "state")
	engine, err := servers.NewEngine(folder, state)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	host, cancel := context.WithCancel(context.Background())
	defer cancel()
	job := &permanentJob{engine: engine, host: host, credentials: insecure.NewCredentials(), cfg: conf.Config{NoMDNS: true, SyncInterval: 10 * time.Millisecond}}
	defer job.set(context.Background(), false)
	if err = job.set(host, true); err != nil {
		t.Fatal(err)
	}
	first := job.active()
	if first == nil {
		t.Fatal("not started")
	}
	if err = job.set(host, false); err != nil {
		t.Fatal(err)
	}
	if job.active() != nil || first.Err() == nil || host.Err() != nil {
		t.Fatal("job stop crossed host lifetime boundary")
	}
	if duplicate, err := servers.NewEngine(folder, state); err == nil {
		duplicate.Close()
		t.Fatal("stopped job released its history lock")
	}
	if err = os.WriteFile(filepath.Join(folder, "after-stop"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = job.set(host, true); err != nil {
		t.Fatal(err)
	}
	if job.active() == nil || job.active() == first {
		t.Fatal("job context not renewed")
	}
	deadline := time.Now().Add(time.Second)
	for len(engine.StoredManifest().Files) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(engine.StoredManifest().Files) == 0 {
		t.Fatal("resumed watcher did not observe changes")
	}
}

func TestPermanentJobFailedInitialStatusRollsBackWorkers(t *testing.T) {
	root := t.TempDir()
	folder, state := filepath.Join(root, "folder"), filepath.Join(root, "state")
	engine, err := servers.NewEngine(folder, state)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	host, cancel := context.WithCancel(context.Background())
	defer cancel()
	job := &permanentJob{engine: engine, host: host, credentials: insecure.NewCredentials(), cfg: conf.Config{NoMDNS: true, SyncInterval: 10 * time.Millisecond}}
	defer job.set(context.Background(), false)
	// An atomic file publication cannot replace a directory. This remains a
	// deterministic error even when tests run with elevated file permissions.
	obstacle := filepath.Join(state, "status.json")
	if err := os.Mkdir(obstacle, 0700); err != nil {
		t.Fatal(err)
	}
	if err := job.set(host, true); err == nil {
		t.Fatal("expected initial status publication to fail")
	}
	if job.active() != nil || host.Err() != nil {
		t.Fatal("failed startup left a running job or canceled the host")
	}
	if job.connections != nil || job.cancel != nil || job.discovery != nil {
		t.Fatal("failed startup retained worker handles")
	}
	joined := make(chan struct{})
	go func() { job.wg.Wait(); close(joined) }()
	select {
	case <-joined:
	case <-time.After(time.Second):
		t.Fatal("failed startup did not join its workers before returning")
	}
	if duplicate, err := servers.NewEngine(folder, state); err == nil {
		duplicate.Close()
		t.Fatal("failed job startup released the daemon's history lock")
	}
	if err := os.Remove(obstacle); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "retry.txt"), []byte("retry after failed status publication"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := job.set(host, true); err != nil {
		t.Fatalf("retry startup: %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for len(engine.StoredManifest().Files) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if job.active() == nil || len(engine.StoredManifest().Files) == 0 {
		t.Fatal("retry did not restart the watcher")
	}
}
