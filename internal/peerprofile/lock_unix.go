//go:build linux || darwin

package peerprofile

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// Lock serializes the check/start/attach sequence. The host still holds the
// separate control socket lock throughout its lifetime, including when run
// directly by a supervisor. Directory descriptors close on exec.
func Lock(ctx context.Context, profile string) (*os.File, error) {
	if err := os.MkdirAll(profile, 0700); err != nil {
		return nil, err
	}
	dir, err := os.Open(profile)
	if err != nil {
		return nil, err
	}
	return lockDir(ctx, dir)
}

// LockNew rejects a redirected slot before locking it. In particular, a
// link back to the already locked parent would wait for itself forever.
func LockNew(ctx context.Context, profile string) (*os.File, error) {
	if err := os.Mkdir(profile, 0700); err != nil && !os.IsExist(err) {
		return nil, err
	}
	return LockExisting(ctx, profile)
}

// LockExisting rejects links and never recreates a profile removed since
// it was listed in setup.
func LockExisting(ctx context.Context, profile string) (*os.File, error) {
	fd, err := unix.Open(profile, unix.O_DIRECTORY|unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("open private profile directory: %w", err)
	}
	return lockDir(ctx, os.NewFile(uintptr(fd), profile))
}

func lockDir(ctx context.Context, dir *os.File) (*os.File, error) {
	var err error
	var st unix.Stat_t
	if err = unix.Fstat(int(dir.Fd()), &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR || st.Uid != uint32(os.Geteuid()) {
		dir.Close()
		return nil, fmt.Errorf("use a profile directory owned by the current user")
	}
	tick := time.NewTicker(40 * time.Millisecond)
	defer tick.Stop()
	for {
		if err = unix.Flock(int(dir.Fd()), unix.LOCK_EX|unix.LOCK_NB); err == nil {
			return dir, nil
		}
		if !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EAGAIN) {
			dir.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
			dir.Close()
			return nil, fmt.Errorf("waiting for peer startup: %w", ctx.Err())
		case <-tick.C:
		}
	}
}
