package peerprofile

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// Darwin has no abstract Unix addresses. Use the system temporary directory
// shared by shells, launchd and desktop users, independent of user TMPDIR.
// Never write to or unlink the lock file. A crash releases the kernel flock.
func tryHost(name string) (*os.File, error) {
	path := "/private/tmp/" + name + ".lock"
	const flags = unix.O_RDONLY | unix.O_NONBLOCK | unix.O_NOFOLLOW | unix.O_CLOEXEC
	fd, err := unix.Open(path, flags|unix.O_CREAT|unix.O_EXCL, 0644)
	if errors.Is(err, unix.EEXIST) {
		fd, err = unix.Open(path, flags, 0)
	} else if err == nil {
		// Even with a private umask a future user must be able to take
		// this lock. Only chmod the empty file we just created.
		if err := unix.Fchmod(fd, 0644); err != nil {
			unix.Close(fd)
			return nil, err
		}
	}
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 {
		f.Close()
		return nil, errors.New("unsafe GoSync host lock")
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, ErrHostRunning
		}
		return nil, err
	}
	return f, nil
}
