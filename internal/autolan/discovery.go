// Package autolan discovers standalone download peers on directly connected
// private networks. Advertisements are candidates, never proof of identity.
package autolan

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/TypeTerrors/go_sync/internal/mdns"
	"github.com/grandcat/zeroconf"
)

// Compatibility belongs to this wire protocol, not to the binary version.
const service = "_gosync-lan._tcp"
const protocol = "protocol=1"
const lifetime = 2 * time.Minute

// YOLO is a separate, mutually administered password group. Its membership
// comes from the authenticated transport, never from an advertised capability.
const YOLO = "yolo"

type endpoint struct {
	cert *x509.Certificate
	seen time.Time
}

// Discovery and TLS must agree on when the old certificate stops pinning
// the address. A fresh advertisement can take its place at that instant.
func (p endpoint) current(now time.Time) bool {
	age := now.Sub(p.seen)
	return age >= 0 && age < lifetime
}

type Network struct {
	pair  tls.Certificate
	id    string
	key   []byte
	yolo  bool
	link  *Link
	mu    sync.RWMutex
	peers map[netip.AddrPort]endpoint
}

func New(pair tls.Certificate, key []byte) (*Network, error) {
	return NewOnLink(pair, key, nil)
}

// NewYOLO separates the TLS proofs even if two profiles were given the same
// key material. On the wire both look like ordinary password-protected LANs.
func NewYOLO(pair tls.Certificate, key []byte, link *Link) (*Network, error) {
	if len(key) != 32 {
		return nil, errors.New("YOLO requires a password")
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("GoSync YOLO v1 transport"))
	n, err := NewOnLink(pair, mac.Sum(nil), link)
	if err != nil {
		return nil, err
	}
	n.yolo = true
	return n, nil
}

func NewOnLink(pair tls.Certificate, key []byte, link *Link) (*Network, error) {
	if link != nil && len(key) != 32 {
		return nil, errors.New("--lan-interface requires a Named LAN")
	}
	if len(pair.Certificate) != 1 || (len(key) != 0 && len(key) != 32) {
		return nil, errors.New("invalid LAN identity or network key")
	}
	cert, err := parseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, err
	}
	priv, ok := pair.PrivateKey.(*ecdsa.PrivateKey)
	if !ok || !priv.PublicKey.Equal(cert.PublicKey) {
		return nil, errors.New("LAN identity and private key do not match")
	}
	pair.Leaf = cert
	return &Network{pair: pair, id: deviceID(cert.Raw), key: slices.Clone(key), link: link, peers: make(map[netip.AddrPort]endpoint)}, nil
}

func deviceID(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:16])
}

func parseCertificate(der []byte) (*x509.Certificate, error) {
	if len(der) > 900 {
		return nil, errors.New("oversized LAN certificate")
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	key, ok := cert.PublicKey.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() || cert.IsCA || cert.KeyUsage&x509.KeyUsageDigitalSignature == 0 ||
		!slices.Contains(cert.ExtKeyUsage, x509.ExtKeyUsageClientAuth) || !slices.Contains(cert.ExtKeyUsage, x509.ExtKeyUsageServerAuth) ||
		!slices.Contains(cert.DNSNames, "gosync") || time.Now().Before(cert.NotBefore) || time.Now().After(cert.NotAfter) {
		return nil, errors.New("invalid LAN peer certificate")
	}
	return cert, nil
}

func (n *Network) Mode() string {
	if n.yolo {
		return YOLO
	}
	return n.discoveryMode()
}

func (n *Network) discoveryMode() string {
	if len(n.key) != 0 {
		return "named"
	}
	return "open"
}

func (n *Network) advertisement() []string {
	// Only the public leaf is advertised. Never publish a network name, key,
	// key hash or reusable challenge response. DNS TXT strings have a 255-byte limit.
	txt := []string{protocol, "mode=" + n.discoveryMode()}
	raw := base64.RawStdEncoding.EncodeToString(n.pair.Leaf.Raw)
	for len(raw) > 0 {
		end := min(220, len(raw))
		txt = append(txt, "cert="+raw[:end])
		raw = raw[end:]
	}
	return txt
}

func (n *Network) observe(e *zeroconf.ServiceEntry, prefixes []netip.Prefix) {
	if e == nil || e.TTL == 0 || e.Port <= 0 || e.Port > 65535 ||
		len(e.Text) < 3 || len(e.Text) > 8 || e.Text[0] != protocol || e.Text[1] != "mode="+n.discoveryMode() {
		return
	}
	var b strings.Builder
	for _, s := range e.Text[2:] {
		part, ok := strings.CutPrefix(s, "cert=")
		if !ok || len(part) > 220 {
			return
		}
		b.WriteString(part)
	}
	der, err := base64.RawStdEncoding.DecodeString(b.String())
	id := deviceID(der)
	epoch, match := strings.CutPrefix(e.Instance, "gs-"+id+"-")
	if err != nil || id == n.id || !match || len(epoch) != 12 {
		return
	}
	cert, err := parseCertificate(der)
	if err != nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now()
	for _, ips := range [][]net.IP{e.AddrIPv4, e.AddrIPv6} {
		for _, ip := range ips {
			addr, ok := netip.AddrFromSlice(ip)
			addr = addr.Unmap()
			if !ok || !onLink(addr, prefixes) {
				continue
			}
			ap := netip.AddrPortFrom(addr, uint16(e.Port))
			if old, found := n.peers[ap]; found {
				// Don't replace an active endpoint just because someone
				// announced a new key for the same IP and port.
				if !old.cert.Equal(cert) && old.current(now) {
					continue
				}
			} else if len(n.peers) >= 128 {
				continue
			}
			n.peers[ap] = endpoint{cert: cert, seen: now}
		}
	}
}

func onLink(a netip.Addr, prefixes []netip.Prefix) bool {
	if !a.IsPrivate() && !(a.Is4() && a.IsLinkLocalUnicast()) {
		return false
	}
	return slices.ContainsFunc(prefixes, func(p netip.Prefix) bool { return p.Contains(a) })
}

func interfaces() ([]net.Interface, []netip.Prefix) {
	var ifaces []net.Interface
	var prefixes []netip.Prefix
	all, _ := net.Interfaces()
	for _, iface := range all {
		if !usable(iface) {
			continue
		}
		addresses, _ := iface.Addrs()
		start := len(prefixes)
		for _, ip := range addresses {
			p, err := netip.ParsePrefix(ip.String())
			if err == nil && p.Bits() > 0 && onLink(p.Addr(), []netip.Prefix{p}) {
				prefixes = append(prefixes, p)
			}
		}
		if len(prefixes) > start {
			ifaces = append(ifaces, iface)
		}
	}
	return ifaces, prefixes
}

func (n *Network) Addresses() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []string
	now := time.Now()
	for ap, p := range n.peers {
		if !p.current(now) {
			delete(n.peers, ap)
			continue
		}
		out = append(out, ap.String())
	}
	slices.Sort(out)
	return out
}

// Start also works offline. Rejoin multicast after interface changes, and
// periodically renew the browse because zeroconf suppresses duplicate entries.
func (n *Network) Start(parent context.Context, port int, failed func(error)) (func(), error) {
	if n.link != nil {
		return n.startScoped(parent, port, failed)
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			ifaces, prefixes := interfaces()
			if len(ifaces) > 0 {
				// Browse caches instance names until the next round. A new
				// port or interface must be visible even if the other host
				// missed the old goodbye. Only the certificate defines the ID.
				instance := "gs-" + n.id + "-" + rand.Text()[:12]
				s, err := zeroconf.Register(instance, service, "local.", port, n.advertisement(), ifaces)
				if err == nil {
					n.browse(ctx, ifaces, prefixes)
					s.Shutdown()
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
		}
	}()
	return func() { cancel(); <-done }, nil
}

func (n *Network) browse(ctx context.Context, ifaces []net.Interface, prefixes []netip.Prefix) {
	check := time.NewTicker(5 * time.Second)
	defer check.Stop()
	for ctx.Err() == nil {
		round, cancel := context.WithTimeout(ctx, 40*time.Second)
		records, err := mdns.Browse(round, service, ifaces)
		if err != nil {
			cancel()
			return
		}
		changed := false
		for records != nil {
			select {
			case entry, ok := <-records:
				if !ok {
					records = nil
					continue
				}
				if !changed {
					n.observe(entry, prefixes)
				}
			case <-check.C:
				_, current := interfaces()
				if !slices.Equal(current, prefixes) {
					changed = true
					cancel()
				}
			}
		}
		expired := round.Err() != nil
		cancel()
		if changed || !expired {
			n.mu.Lock()
			clear(n.peers)
			n.mu.Unlock()
			return
		}
	}
}
