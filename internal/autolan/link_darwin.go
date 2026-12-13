package autolan

import "golang.org/x/sys/unix"

func (l Link) bind(fd uintptr) error {
	if l.prefix.Addr().Is4() {
		return unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, l.iface.Index)
	}
	return unix.SetsockoptInt(int(fd), unix.IPPROTO_IPV6, unix.IPV6_BOUND_IF, l.iface.Index)
}
