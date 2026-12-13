package autolan

import (
	"bytes"
	"net"
	"net/netip"
	"strings"
	"testing"

	dns "golang.org/x/net/dns/dnsmessage"
)

func TestNamedLinkSelection(t *testing.T) {
	for _, tt := range []struct {
		addrs []string
		want  string
	}{
		{[]string{"127.0.0.1/8", "0.0.0.0/0", "fe80::1/64", "192.0.2.5/24", "10.1.1.1/32", "fd00::1/128"}, ""},
		{[]string{"169.254.5.1/16"}, "169.254.5.1/16"},
		{[]string{"fd00:1::4/64", "169.254.5.1/16"}, "fd00:1::4/64"},
		{[]string{"169.254.5.1/16", "fd00:1::4/64", "10.77.1.1/24", "192.168.7.10/24"}, "10.77.1.1/24"},
	} {
		var addrs []net.Addr
		for _, cidr := range tt.addrs {
			ip, p, err := net.ParseCIDR(cidr)
			if err != nil {
				t.Fatal(err)
			}
			p.IP = ip
			addrs = append(addrs, p)
		}
		got := selectAddress(addrs)
		if tt.want == "" && got.IsValid() || tt.want != "" && got.String() != tt.want {
			t.Fatal(tt.addrs, got)
		}
	}
	const up = net.FlagUp | net.FlagMulticast | net.FlagRunning
	for _, flags := range []net.Flags{0, up &^ net.FlagRunning, up &^ net.FlagMulticast, up | net.FlagPointToPoint, up | net.FlagLoopback} {
		if _, err := linkFor(net.Interface{Index: 1, Name: "blocked", Flags: flags}); err == nil {
			t.Fatal("accepted", flags)
		}
	}
	for _, name := range []string{"", " ", "absent-interface-for-test", "bad\x00name", "bad\nname"} {
		if _, err := SelectLink(name); err == nil {
			t.Fatal("invalid name accepted")
		}
	}
}

func TestNamedLinkPackets(t *testing.T) {
	key := bytes.Repeat([]byte{37}, 32)
	for _, subnet := range []string{"10.77.1.1/24", "fd00:77:1::1/64"} {
		t.Run(subnet, func(t *testing.T) {
			prefix := netip.MustParsePrefix(subnet)
			link := &Link{prefix: prefix}
			id := node(t, key)
			if _, err := NewOnLink(id.pair, nil, link); err == nil {
				t.Fatal("allowed selection without a key")
			}
			n, err := NewOnLink(id.pair, key, link)
			if err != nil {
				t.Fatal(err)
			}
			query, announcement, err := n.packets(41345)
			if err != nil {
				t.Fatal(err)
			}
			var q, msg dns.Message
			if err = q.Unpack(query); err != nil || len(q.Questions) != 1 || q.Questions[0].Name.String() != serviceName {
				t.Fatal("invalid query", err)
			}
			if err = msg.Unpack(announcement); err != nil || !msg.Response || len(announcement) > 1400 || bytes.Contains(announcement, key) {
				t.Fatal("bad announcement", len(announcement), err)
			}
			e := scopedEntry(&msg, prefix.Addr())
			if e == nil || e.Port != 41345 || e.TTL != 120 || len(e.AddrIPv4)+len(e.AddrIPv6) != 1 {
				t.Fatalf("bad record: %+v", e)
			}
			other := node(t, key)
			other.observe(e, []netip.Prefix{prefix})
			if peers := other.Addresses(); len(peers) != 1 || peers[0] != net.JoinHostPort(n.link.Address(), "41345") {
				t.Fatal(peers)
			}
			if scopedEntry(&msg, prefix.Addr().Next()) != nil {
				t.Fatal("accepted another source's announcement")
			}
			msg.Additionals[1].Header.TTL = 0
			if scopedEntry(&msg, prefix.Addr()) != nil {
				t.Fatal("accepted expired identity")
			}
			msg.Additionals = nil
			if scopedEntry(&msg, prefix.Addr()) != nil {
				t.Fatal("accepted missing records")
			}
		})
	}
}

func TestNamedLinkRejectsRoutedDial(t *testing.T) {
	link := Link{prefix: netip.MustParsePrefix("10.77.1.1/24")}
	for _, addr := range []string{"hostname:10", "127.0.0.1:10", "10.77.2.1:10", "10.77.1.1:0", "[fd00::1]:10"} {
		if _, err := link.DialContext(t.Context(), addr); err == nil || !strings.Contains(err.Error(), "outside") {
			t.Fatal(addr, err)
		}
	}
}
