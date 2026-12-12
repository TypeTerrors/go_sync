//go:build darwin || linux

package downloads

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

const noFollow = unix.O_NOFOLLOW
const directoryOnly = unix.O_DIRECTORY

func identityOfEntry(info os.FileInfo) (diskID, error) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Geteuid() || !info.IsDir() && !privateFile(info) {
		return diskID{}, errors.New("unexpected download entry")
	}
	return diskID{Device: uint64(st.Dev), Inode: st.Ino}, nil
}

func identity(info os.FileInfo) (diskID, error) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || int(st.Uid) != os.Geteuid() {
		return diskID{}, errors.New("choose a directory owned by this account")
	}
	return diskID{Device: uint64(st.Dev), Inode: st.Ino}, nil
}

func privateFile(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && st.Nlink == 1 && int(st.Uid) == os.Geteuid()
}

func capacity(dir *os.File, need int64) error {
	var st unix.Statfs_t
	if err := unix.Fstatfs(int(dir.Fd()), &st); err != nil {
		return err
	}
	if st.Bsize < 1 || uint64(max(need, 1)) > uint64(st.Bavail)*uint64(st.Bsize) {
		return errors.New("insufficient free space")
	}
	return unix.Access(dir.Name(), unix.W_OK|unix.X_OK)
}
