package sessions

import (
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/grandcat/zeroconf"
)

const serviceType = "_gosync-session._tcp"

// Discover advertises host capability, independently of the permanent folder's
// discovery namespace. Device selection never grants access to a destination.
func (m *Manager) Discover(parent context.Context) (func(), error) {
	ctx, cancel := context.WithCancel(parent)
	stopManager := context.AfterFunc(m.ctx, cancel)
	instance := "gosync-session-" + m.device.ID
	server, err := zeroconf.Register(instance, serviceType, "local.", m.cfg.Port, []string{"protocol=1", "device=" + m.device.ID}, nil)
	if err != nil {
		stopManager()
		cancel()
		return nil, err
	}
	resolver, err := zeroconf.NewResolver(nil)
	if err != nil {
		server.Shutdown()
		stopManager()
		cancel()
		return nil, err
	}
	entries := make(chan *zeroconf.ServiceEntry, 32)
	if err = resolver.Browse(ctx, serviceType, "local.", entries); err != nil {
		server.Shutdown()
		stopManager()
		cancel()
		return nil, err
	}
	done := make(chan struct{})
	var once sync.Once
	go func() {
		defer close(done)
		defer server.Shutdown()
		defer stopManager()
		seen := map[string]time.Time{}
		for {
			select {
			case <-ctx.Done():
				return
			case entry, ok := <-entries:
				if !ok {
					return
				}
				if entry.Instance == instance || entry.TTL == 0 || entry.Port < 1 || entry.Port > 65535 {
					continue
				}
				compatible := false
				id := ""
				for _, txt := range entry.Text {
					if txt == "protocol=1" {
						compatible = true
					}
					if strings.HasPrefix(txt, "device=") {
						id = strings.TrimPrefix(txt, "device=")
					}
				}
				if !compatible || !validHex(id, 16) || id == m.device.ID {
					continue
				}
				// A bounded resolver loop avoids spawning goroutines for untrusted LAN ads.
				ips := append(append([]net.IP{}, entry.AddrIPv4...), entry.AddrIPv6...)
				for _, ip := range ips {
					address := net.JoinHostPort(ip.String(), strconv.Itoa(entry.Port))
					if time.Since(seen[address]) < 30*time.Second {
						continue
					}
					if len(seen) > 512 {
						seen = map[string]time.Time{}
					}
					seen[address] = time.Now()
					p, err := m.addPeer(ctx, address, id)
					if err == nil && p.ID == id {
						break
					}
					if ctx.Err() != nil {
						return
					}
				}
			}
		}
	}()
	return func() { once.Do(cancel); <-done }, nil
}
