//go:build linux || darwin

package control

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"

	"github.com/TypeTerrors/go_sync/internal/pathguard"
	"golang.org/x/sys/unix"
)

func Supported() bool { return true }

// Prefer state-local sockets so minimal headless containers need no writable
// /tmp or user runtime directory. Long paths use a private, short fallback that
// fits macOS's Unix socket address limit.
func SocketPath(state string) string {
	// A launcher computes the address before the daemon creates its state
	// directory. Resolve existing parents (including /tmp on macOS) before
	// picking a socket or hashing the path, just as the listener will.
	if resolved, err := pathguard.Resolve(state); err == nil {
		state = resolved
	} else if abs, err := filepath.Abs(state); err == nil {
		state = abs
	}
	if direct := filepath.Join(state, "control", "daemon.sock"); len(direct) <= 100 {
		return direct
	}
	key := sha256.Sum256([]byte(state))
	base := "/tmp"
	if runtime.GOOS == "linux" {
		// systemd's PrivateTmp isolates /tmp. /run/user is shared with local UI
		// clients and remains private to this user across service namespaces.
		candidate := fmt.Sprintf("/run/user/%d", os.Geteuid())
		var st unix.Stat_t
		if unix.Lstat(candidate, &st) == nil && st.Mode&unix.S_IFMT == unix.S_IFDIR && st.Uid == uint32(os.Geteuid()) && st.Mode&0077 == 0 {
			base = candidate
		}
	}
	return filepath.Join(base, fmt.Sprintf("gosync-control-%d", os.Geteuid()), fmt.Sprintf("%x.sock", key[:16]))
}

type Endpoint struct {
	net.Listener
	lock *os.File
	path string
	info os.FileInfo
}

// A closed listener may belong to a host that is still saving checkpoints.
// The host removes the socket and releases its lock after its last write.
// A crash leaves the path behind but the kernel releases the lock.
func endpointOwned(socket string) (bool, error) {
	info, err := os.Lstat(socket)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		return false, err
	}
	// Observing a stopped peer must never create a profile or lock file.
	fd, err := unix.Open(socket+".lock", unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if errors.Is(err, unix.ENOENT) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer unix.Close(fd)
	err = unix.Flock(fd, unix.LOCK_SH|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
		return true, nil
	}
	return false, err
}

func Listen(state string) (*Endpoint, error) {
	path := SocketPath(state)
	directory := filepath.Dir(path)
	if err := os.Mkdir(directory, 0700); err != nil && !os.IsExist(err) {
		return nil, err
	}
	var st unix.Stat_t
	if err := unix.Lstat(directory, &st); err != nil {
		return nil, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR || st.Uid != uint32(os.Geteuid()) || st.Mode&0077 != 0 {
		return nil, fmt.Errorf("unsafe local control directory %s", directory)
	}
	fd, err := unix.Open(path+".lock", unix.O_CREAT|unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	lock := os.NewFile(uintptr(fd), path+".lock")
	if err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("another GoSync daemon owns this state: %w", err)
	}
	fail := func(err error) (*Endpoint, error) { lock.Close(); return nil, err }
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return fail(fmt.Errorf("refusing to replace non-socket local control path"))
		}
		if err = os.Remove(path); err != nil {
			return fail(err)
		}
	} else if !os.IsNotExist(err) {
		return fail(err)
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return fail(err)
	}
	// Endpoint.Close removes only this exact socket inode; a replacement path
	// must not be unlinked by net.UnixListener's default Close behavior.
	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	if err = os.Chmod(path, 0600); err != nil {
		listener.Close()
		return fail(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		listener.Close()
		return fail(err)
	}
	return &Endpoint{Listener: listener, lock: lock, path: path, info: info}, nil
}
func (e *Endpoint) Close() error {
	err := e.Listener.Close()
	if info, statErr := os.Lstat(e.path); statErr == nil && os.SameFile(e.info, info) {
		_ = os.Remove(e.path)
	}
	_ = e.lock.Close()
	return err
}

// Checking the kernel's peer identity also protects against replacing a socket
// path beneath an existing group-writable state directory. Filesystem privacy
// alone cannot establish which user owns the process on the other end.
func checkPeerUser(conn net.Conn) error {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return fmt.Errorf("local control requires a Unix socket")
	}
	raw, err := unixConn.SyscallConn()
	if err != nil {
		return err
	}
	var uid uint32
	var credentialErr error
	if err = raw.Control(func(fd uintptr) { uid, credentialErr = peerUser(fd) }); err != nil {
		return err
	}
	if credentialErr != nil {
		return credentialErr
	}
	if uid != uint32(os.Geteuid()) {
		return fmt.Errorf("local control peer belongs to another user")
	}
	return nil
}
