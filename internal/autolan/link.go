package autolan

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"syscall"
)

// Link pins one address, its directly attached subnet and the OS interface.
// A service restart resolves the saved name again, for example after DHCP.
type Link struct {
	iface  net.Interface
	prefix netip.Prefix
}

func (l Link) Name() string    { return l.iface.Name }
func (l Link) Address() string { return l.prefix.Addr().String() }

// Pick the first private IPv4 address, then IPv6 ULA, then IPv4 link-local.
// Use exactly the same endpoint for announcements, listening and dialing.
func selectAddress(addrs []net.Addr) netip.Prefix {
	var ula, local netip.Prefix
	for _, a := range addrs {
		p, err := netip.ParsePrefix(a.String())
		if err != nil || p.Bits() <= 0 || p.Bits() == p.Addr().BitLen() || p.Addr().Is4In6() {
			continue
		}
		ip := p.Addr()
		switch {
		case ip.Is4() && ip.IsPrivate():
			return p
		case ip.Is6() && ip.IsPrivate() && !ula.IsValid():
			ula = p
		case ip.Is4() && ip.IsLinkLocalUnicast() && !local.IsValid():
			local = p
		}
	}
	if ula.IsValid() {
		return ula
	}
	return local
}

func usable(i net.Interface) bool {
	return i.Flags&(net.FlagUp|net.FlagMulticast) == net.FlagUp|net.FlagMulticast &&
		i.Flags&(net.FlagLoopback|net.FlagPointToPoint) == 0
}

func linkFor(i net.Interface) (*Link, error) {
	if !usable(i) || i.Flags&net.FlagRunning == 0 || i.Index <= 0 {
		return nil, fmt.Errorf("LAN interface %q must be up, running, multicast-capable and neither loopback nor point-to-point", i.Name)
	}
	addrs, err := i.Addrs()
	if err != nil {
		return nil, err
	}
	p := selectAddress(addrs)
	if !p.IsValid() {
		return nil, fmt.Errorf("LAN interface %q has no directly connected private subnet", i.Name)
	}
	return &Link{i, p}, nil
}

// SelectLink never interprets a missing or unusable name as "all interfaces".
func SelectLink(name string) (*Link, error) {
	if name == "" || strings.TrimSpace(name) != name || strings.ContainsAny(name, "\x00\r\n") {
		return nil, errors.New("choose one exact interface name with --lan-interface")
	}
	i, err := net.InterfaceByName(name)
	if err != nil {
		return nil, fmt.Errorf("LAN interface %q unavailable, check gosync peer interfaces: %w", name, err)
	}
	return linkFor(*i)
}

// Links is read-only. Listing choices neither joins groups nor starts a peer.
func Links() ([]Link, error) {
	all, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var choices []Link
	for _, i := range all {
		if l, err := linkFor(i); err == nil {
			choices = append(choices, *l)
		}
	}
	return choices, nil
}

func (l Link) current() error {
	now, err := SelectLink(l.Name())
	if err != nil {
		return err
	}
	if now.iface.Index != l.iface.Index || !slices.Equal(l.iface.HardwareAddr, now.iface.HardwareAddr) || l.prefix != now.prefix {
		return fmt.Errorf("LAN interface %q changed, restart the peer to select its current address", l.Name())
	}
	return nil
}

func (l Link) control(_, _ string, raw syscall.RawConn) error {
	var bindErr error
	if err := raw.Control(func(fd uintptr) { bindErr = l.bind(fd) }); err != nil {
		return err
	}
	if bindErr != nil {
		return fmt.Errorf("cannot bind to LAN interface %q: %w", l.Name(), bindErr)
	}
	return nil
}

func (l Link) Listen(ctx context.Context, port string) (net.Listener, error) {
	if err := l.current(); err != nil {
		return nil, err
	}
	cfg := net.ListenConfig{Control: l.control}
	return cfg.Listen(ctx, "tcp", net.JoinHostPort(l.Address(), port))
}

func (l Link) allows(ip netip.Addr) bool {
	return l.prefix.Contains(ip) && (ip.IsPrivate() || ip.Is4() && ip.IsLinkLocalUnicast())
}

// Reject routed addresses before the first SYN, even if a peer was cached.
func (l Link) DialContext(ctx context.Context, target string) (net.Conn, error) {
	ap, err := netip.ParseAddrPort(target)
	if err != nil || !l.allows(ap.Addr()) || ap.Port() == 0 {
		return nil, errors.New("peer outside the selected LAN interface")
	}
	if err := l.current(); err != nil {
		return nil, err
	}
	d := net.Dialer{LocalAddr: &net.TCPAddr{IP: l.prefix.Addr().AsSlice()}, Control: l.control}
	return d.DialContext(ctx, "tcp", ap.String())
}
