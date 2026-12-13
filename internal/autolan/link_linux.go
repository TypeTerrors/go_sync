package autolan

import "golang.org/x/sys/unix"

func (l Link) bind(fd uintptr) error {
	return unix.BindToDevice(int(fd), l.Name())
}
