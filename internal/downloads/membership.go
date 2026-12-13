package downloads

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/TypeTerrors/go_sync/internal/peerprofile"
	"github.com/TypeTerrors/go_sync/internal/statefile"
	pb "github.com/TypeTerrors/go_sync/proto"
)

// Open LAN membership is local to each persistent holder. Only direct,
// certificate-authenticated service conversations count. Browsing mDNS,
// progress forwarded by another machine and hostnames never create entries.
type membership struct {
	mu    sync.Mutex
	state serviceRoster
}

type serviceRoster struct {
	Owner   string
	Members map[string]member
}

type member struct {
	// A new local token on rejoining invalidates old job eligibility.
	Token string
	Seen  time.Time
}

const serviceRetention = 30 * 24 * time.Hour

func (m *Manager) rosterPath() string { return filepath.Join(m.cfg.StateDir, "services.json") }

func (m *Manager) openLAN() bool {
	return !m.cfg.Private && m.cfg.LAN != nil && m.cfg.LAN.Mode() == "open"
}

func (m *Manager) loadRoster() error {
	m.roster.state = serviceRoster{Owner: m.cfg.Device.ID, Members: map[string]member{}}
	b, err := os.ReadFile(m.rosterPath())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var saved serviceRoster
	if err = json.Unmarshal(b, &saved); err != nil {
		return err
	}
	if saved.Owner != m.cfg.Device.ID || m.cfg.LAN == nil || m.cfg.LAN.Mode() != "open" {
		return statefile.Write(m.rosterPath(), m.roster.state)
	}
	if len(saved.Members) > maxMembers {
		return errors.New("too many remembered services")
	}
	for id, entry := range saved.Members {
		if !validID(id) || id == saved.Owner || entry.Token == "" || len(entry.Token) > 64 || entry.Seen.IsZero() {
			return errors.New("invalid remembered service")
		}
		if entry.current(time.Now()) {
			m.roster.state.Members[id] = entry
		}
	}
	return nil
}

func (s member) current(now time.Time) bool {
	return s.Token != "" && !s.Seen.After(now) && now.Sub(s.Seen) < serviceRetention
}

// observeService runs only after transport authentication. Do not refresh
// permanent membership from a roaming interactive client.
func (m *Manager) observeService(id string, hello *pb.DownloadHello) error {
	if !m.openLAN() || m.cfg.Lifetime.Temporary() {
		return nil
	}
	r := &m.roster
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	old, known := r.state.Members[id]
	eligible := hello.Role == peerprofile.Service && hello.ReceiveMode != "off"
	if !eligible && !known || eligible && old.current(now) && now.Sub(old.Seen) < time.Hour {
		return nil
	}
	next := serviceRoster{Owner: m.cfg.Device.ID, Members: maps.Clone(r.state.Members)}
	for other, entry := range next.Members {
		if !entry.current(now) {
			delete(next.Members, other)
		}
	}
	if !eligible {
		delete(next.Members, id)
	} else if len(next.Members) < maxMembers || old.current(now) {
		if !old.current(now) {
			old.Token = rand.Text()
		}
		old.Seen = now
		next.Members[id] = old
	} else {
		return nil
	}
	if err := statefile.Write(m.rosterPath(), next); err != nil {
		return err
	}
	r.state = next
	return nil
}

// Freeze the eligible set at the time this holder accepts a live job. A
// service first seen later can still participate live, never retroactively.
func (m *Manager) catchUpSet(h manifest) map[string]string {
	if !m.openLAN() || m.cfg.Lifetime.Temporary() || len(h.Targets) > 0 {
		return nil
	}
	m.roster.mu.Lock()
	defer m.roster.mu.Unlock()
	result := map[string]string{}
	for id, entry := range m.roster.state.Members {
		if id != h.Origin && entry.current(time.Now()) {
			result[id] = entry.Token
		}
	}
	return result
}

func (j *job) canCatchUp(id string) bool {
	token := j.rec.CatchUp[id]
	if token == "" || j.host.cfg.Lifetime.Temporary() {
		return false
	}
	r := &j.host.roster
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.state.Members[id]
	return token == s.Token && s.current(time.Now())
}
