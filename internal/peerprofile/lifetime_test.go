package peerprofile

import (
	"sync"
	"testing"
	"time"
)

func TestLastTerminalAndPromotion(t *testing.T) {
	stopped := make(chan struct{})
	l := NewLifetime(true, func() { close(stopped) })
	l.Arm()
	_, first, err := l.Attach()
	if err != nil {
		t.Fatal(err)
	}
	_, second, err := l.Attach()
	if err != nil {
		t.Fatal(err)
	}
	first()
	first()
	if l.Terminals() != 1 || !l.Temporary() {
		t.Fatal("lease released more than once")
	}
	second()
	if err = l.Promote(); err != nil {
		t.Fatal(err)
	}
	if l.Role() != Service || l.Terminals() != 0 {
		t.Fatal("promotion failed")
	}
	select {
	case <-stopped:
		t.Fatal("pending exit stopped a promoted peer")
	case <-time.After(400 * time.Millisecond):
	}
}

func TestOrphanedStartup(t *testing.T) {
	stopped := make(chan struct{})
	l := NewLifetime(true, func() { close(stopped) })
	l.mu.Lock()
	l.expireAfter(time.Millisecond)
	l.mu.Unlock()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("orphaned host kept running")
	}
	if _, _, err := l.Attach(); err == nil {
		t.Fatal("attached to exiting host")
	}
	if l.Promote() == nil {
		t.Fatal("promoted exiting host")
	}
}

func TestConcurrentTerminalPromotion(t *testing.T) {
	l := NewLifetime(true, func() { t.Error("lost the host") })
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			_, release, err := l.Attach()
			if err != nil {
				t.Error(err)
				return
			}
			defer release()
			if err := l.Promote(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if l.Terminals() != 0 || l.Temporary() {
		t.Fatal("unexpected role or terminal count")
	}
}

func TestConcurrentExitKeepsOneTerminalResponsible(t *testing.T) {
	l := NewLifetime(true, func() { t.Error("lost the host") })
	const count = 12
	ids := make([]string, count)
	var wg sync.WaitGroup
	for i := range ids {
		id, release, err := l.Attach()
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		ids[i] = id
	}
	if l.ReserveDetach("") || l.ReserveDetach("stale") {
		t.Fatal("unchecked unknown lease")
	}
	results := make(chan string, count)
	for _, id := range ids {
		wg.Go(func() {
			if !l.ReserveDetach(id) {
				results <- id
			}
		})
	}
	wg.Wait()
	if len(results) != 1 {
		t.Fatalf("expected one exit check, got %d", len(results))
	}
	if l.ReserveDetach(<-results) {
		t.Fatal("last terminal skipped a second exit check")
	}
	if err := l.Promote(); err != nil {
		t.Fatal(err)
	}
	if !l.ReserveDetach("") {
		t.Fatal("service is persistent")
	}
}
