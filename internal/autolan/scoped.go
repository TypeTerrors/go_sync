package autolan

import (
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"

	"github.com/grandcat/zeroconf"
	dns "golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// Selecting interfaces in zeroconf only controls group joins and outgoing
// queries. Its wildcard responder can answer queries received on a different
// link when another process joins that group. For an explicit selection use
// one OS-bound socket for both directions and the existing GoSync DNS-SD records.
const serviceName = service + ".local."

func (n *Network) packets(port int) (query, answer []byte, err error) {
	name := dns.MustNewName(serviceName)
	instance := dns.MustNewName("gs-" + n.id + "-" + rand.Text()[:12] + "." + serviceName)
	host := dns.MustNewName("gs-" + n.id + ".local.")
	q := dns.Message{Questions: []dns.Question{{Name: name, Type: dns.TypePTR, Class: dns.ClassINET}}}
	query, err = q.Pack()
	if err != nil {
		return nil, nil, err
	}
	record := func(owner dns.Name, body dns.ResourceBody) dns.Resource {
		return dns.Resource{Header: dns.ResourceHeader{Name: owner, TTL: uint32(lifetime / time.Second), Class: dns.ClassINET}, Body: body}
	}
	addr := n.link.prefix.Addr()
	var address dns.ResourceBody
	if addr.Is4() {
		address = &dns.AResource{A: addr.As4()}
	} else {
		address = &dns.AAAAResource{AAAA: addr.As16()}
	}
	response := dns.Message{
		Header:  dns.Header{Response: true, Authoritative: true},
		Answers: []dns.Resource{record(name, &dns.PTRResource{PTR: instance})},
		Additionals: []dns.Resource{
			record(instance, &dns.SRVResource{Target: host, Port: uint16(port)}),
			record(instance, &dns.TXTResource{TXT: n.advertisement()}),
			record(host, address),
		},
	}
	answer, err = response.Pack()
	return
}

// GoSync sends a complete service entry per datagram. Do not combine records
// across packets, trust unrelated addresses in a reply, or follow a proxy.
func scopedEntry(msg *dns.Message, from netip.Addr) *zeroconf.ServiceEntry {
	records := append(msg.Answers, msg.Additionals...)
	var instance string
	for _, r := range records {
		if ptr, ok := r.Body.(*dns.PTRResource); ok && r.Header.TTL > 0 && r.Header.Name.String() == serviceName {
			instance = ptr.PTR.String()
			break
		}
	}
	label, ok := strings.CutSuffix(instance, "."+serviceName)
	if !ok || !strings.HasPrefix(label, "gs-") {
		return nil
	}
	e := zeroconf.NewServiceEntry(label, service, "local.")
	for _, r := range records {
		if r.Header.TTL == 0 || r.Header.Name.String() != instance {
			continue
		}
		switch body := r.Body.(type) {
		case *dns.SRVResource:
			e.Port, e.HostName, e.TTL = int(body.Port), body.Target.String(), r.Header.TTL
		case *dns.TXTResource:
			e.Text = body.TXT
		}
	}
	if e.Port == 0 || len(e.Text) == 0 {
		return nil
	}
	for _, r := range records {
		if r.Header.TTL == 0 || r.Header.Name.String() != e.HostName {
			continue
		}
		switch a := r.Body.(type) {
		case *dns.AResource:
			if netip.AddrFrom4(a.A) == from {
				e.AddrIPv4 = []net.IP{from.AsSlice()}
				return e
			}
		case *dns.AAAAResource:
			if netip.AddrFrom16(a.AAAA) == from {
				e.AddrIPv6 = []net.IP{from.AsSlice()}
				return e
			}
		}
	}
	return nil
}

// Bind before joining multicast. The interface and source address on each
// packet are explicit even if the host has a different default route.
type mdnsSocket struct {
	*net.UDPConn
	send func([]byte) error
}

func (l Link) multicast(ctx context.Context) (*mdnsSocket, error) {
	network, group := "udp4", &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	if l.prefix.Addr().Is6() {
		network, group.IP = "udp6", net.ParseIP("ff02::fb")
	}
	cfg := net.ListenConfig{Control: l.control}
	conn, err := cfg.ListenPacket(ctx, network, group.String())
	if err != nil {
		return nil, err
	}
	socket := &mdnsSocket{UDPConn: conn.(*net.UDPConn)}
	if network == "udp4" {
		pc := ipv4.NewPacketConn(conn)
		if err = pc.JoinGroup(&l.iface, group); err == nil {
			err = pc.SetMulticastTTL(255)
		}
		cm := ipv4.ControlMessage{IfIndex: l.iface.Index, Src: l.prefix.Addr().AsSlice()}
		socket.send = func(p []byte) error { _, err := pc.WriteTo(p, &cm, group); return err }
	} else {
		pc := ipv6.NewPacketConn(conn)
		if err = pc.JoinGroup(&l.iface, group); err == nil {
			err = pc.SetMulticastHopLimit(255)
		}
		cm := ipv6.ControlMessage{IfIndex: l.iface.Index, Src: l.prefix.Addr().AsSlice()}
		group.Zone = l.Name()
		socket.send = func(p []byte) error { _, err := pc.WriteTo(p, &cm, group); return err }
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return socket, nil
}

func (n *Network) startScoped(parent context.Context, port int, failed func(error)) (func(), error) {
	l := n.link
	if err := l.current(); err != nil {
		return nil, err
	}
	query, answer, err := n.packets(port)
	if err != nil {
		return nil, err
	}
	conn, err := l.multicast(parent)
	if err != nil {
		return nil, fmt.Errorf("join mDNS on %q: %w", l.Name(), err)
	}
	if err = conn.send(query); err == nil {
		err = conn.send(answer)
	}
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("start mDNS on %q: %w", l.Name(), err)
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer conn.Close()
		if err := n.serveScoped(ctx, conn, query, answer); err != nil && ctx.Err() == nil {
			failed(err)
		}
	}()
	return func() { cancel(); conn.Close(); <-done }, nil
}

func (n *Network) serveScoped(ctx context.Context, conn *mdnsSocket, query, answer []byte) error {
	l := n.link
	buf := make([]byte, 9001)
	nextCheck := time.Now().Add(time.Second)
	renew := nextCheck
	var replied time.Time
	for ctx.Err() == nil {
		now := time.Now()
		if !now.Before(nextCheck) {
			if err := l.current(); err != nil {
				return err
			}
			nextCheck = now.Add(time.Second)
			if !now.Before(renew) {
				if err := conn.send(query); err != nil {
					return err
				}
				if err := conn.send(answer); err != nil {
					return err
				}
				renew = now.Add(lifetime / 4)
			}
		}
		if err := conn.SetReadDeadline(nextCheck); err != nil {
			return err
		}
		size, src, err := conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
				continue
			}
			return err
		}
		ip := src.Addr().WithZone("").Unmap()
		if size == len(buf) || src.Port() != 5353 || !l.allows(ip) {
			continue
		}
		var msg dns.Message
		if msg.Unpack(buf[:size]) != nil || msg.Truncated || msg.OpCode != 0 || msg.RCode != dns.RCodeSuccess {
			continue
		}
		if msg.Response {
			if e := scopedEntry(&msg, ip); e != nil {
				n.observe(e, []netip.Prefix{l.prefix})
			}
		} else if time.Since(replied) >= 250*time.Millisecond {
			for _, q := range msg.Questions {
				if q.Name.String() == serviceName && (q.Type == dns.TypePTR || q.Type == dns.TypeALL) {
					if err := conn.send(answer); err != nil {
						return err
					}
					replied = time.Now()
					break
				}
			}
		}
	}
	return ctx.Err()
}
