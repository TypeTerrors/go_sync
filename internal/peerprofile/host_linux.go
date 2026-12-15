package peerprofile

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// Abstract Unix names are exclusive across users and private /tmp mounts
// within a Linux network namespace, including Docker with host networking.
// No filesystem entry, listening port, cleanup script or PID file is needed.
func tryHost(name string) (*os.File, error) {
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	if err := unix.Bind(fd, &unix.SockaddrUnix{Name: "@" + name}); err != nil {
		unix.Close(fd)
		if errors.Is(err, unix.EADDRINUSE) {
			return nil, ErrHostRunning
		}
		return nil, err
	}
	// Bind only. No process should ever accept a connection on this name.
	return os.NewFile(uintptr(fd), name), nil
}
