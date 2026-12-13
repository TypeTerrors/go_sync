package peerprofile

import (
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

const (
	Interactive = "interactive"
	Service     = "service"
)

// Lifetime belongs to one running host. Role is deliberately absent from
// saved settings. A terminal-created host can become a service in place.
type Lifetime struct {
	temporary atomic.Bool
	mu        sync.Mutex
	leases    map[string]bool // true once this terminal has reserved a detach
	stopping  bool
	timer     *time.Timer
	stop      context.CancelFunc
}

func NewLifetime(temporary bool, stop context.CancelFunc) *Lifetime {
	l := &Lifetime{stop: stop, leases: make(map[string]bool)}
	l.temporary.Store(temporary)
	return l
}

// Arm protects against a launcher dying before its first terminal connection.
func (l *Lifetime) Arm() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.Temporary() && len(l.leases) == 0 {
		l.expireAfter(15 * time.Second)
	}
}

// A nil lifetime is an existing persistent workspace.
func (l *Lifetime) Temporary() bool { return l != nil && l.temporary.Load() }

func (l *Lifetime) Role() string {
	if l.Temporary() {
		return Interactive
	}
	return Service
}

func (l *Lifetime) Terminals() int {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.leases)
}

// Each terminal holds a private control connection until it exits, including
// on a crash. Closing a status, tray or progress connection has no effect.
func (l *Lifetime) Attach() (string, func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopping {
		return "", nil, errors.New("the temporary peer is shutting down, reopen GoSync")
	}
	l.disarm()
	id := rand.Text()
	l.leases[id] = false
	return id, sync.OnceFunc(func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.leases, id)
		if len(l.leases) == 0 && l.Temporary() {
			// Allow a concurrent launcher to attach or promote the same peer.
			l.expireAfter(300 * time.Millisecond)
		}
	}), nil
}

// ReserveDetach makes the last-exit decision atomic across terminals. The
// HTTP response can arrive well before the terminal closes its lease. Two
// simultaneous exits must not each rely on the other terminal staying open.
// A missing, canceled or stale lease can only make us check more carefully.
func (l *Lifetime) ReserveDetach(id string) bool {
	if !l.Temporary() {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.leases[id]; !ok {
		return false
	}
	for other, leaving := range l.leases {
		if other != id && !leaving {
			l.leases[id] = true
			return true
		}
	}
	l.leases[id] = false
	return false
}

func (l *Lifetime) Promote() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopping {
		return errors.New("the temporary peer is shutting down, start the service again")
	}
	l.disarm()
	l.temporary.Store(false)
	return nil
}

func (l *Lifetime) disarm() {
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
}

func (l *Lifetime) expireAfter(delay time.Duration) {
	l.disarm()
	var t *time.Timer
	t = time.AfterFunc(delay, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.timer == t && l.Temporary() && len(l.leases) == 0 {
			l.stopping = true
			l.stop()
		}
	})
	l.timer = t
}
