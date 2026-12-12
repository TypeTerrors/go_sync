package peerprofile

import (
	"context"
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
	terminals int
	stopping  bool
	timer     *time.Timer
	stop      context.CancelFunc
}

func NewLifetime(temporary bool, stop context.CancelFunc) *Lifetime {
	l := &Lifetime{stop: stop}
	l.temporary.Store(temporary)
	return l
}

// Arm protects against a launcher dying before its first terminal connection.
func (l *Lifetime) Arm() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.Temporary() && l.terminals == 0 {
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
	return l.terminals
}

// Each terminal holds a private control connection until it exits, including
// on a crash. Closing a status, tray or progress connection has no effect.
func (l *Lifetime) Attach() (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopping {
		return nil, errors.New("the temporary peer is shutting down, reopen GoSync")
	}
	l.disarm()
	l.terminals++
	return sync.OnceFunc(func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.terminals--
		if l.terminals == 0 && l.Temporary() {
			// Allow a concurrent launcher to attach or promote the same peer.
			l.expireAfter(300 * time.Millisecond)
		}
	}), nil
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
		if l.timer == t && l.Temporary() && l.terminals == 0 {
			l.stopping = true
			l.stop()
		}
	})
	l.timer = t
}
