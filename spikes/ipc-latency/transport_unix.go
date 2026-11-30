//go:build darwin || linux

package ipc

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// Listen binds a Unix stream socket at path. The parent directory is created 0700 or must already be a directory (not a symlink) owned by the caller, and the socket is chmod 0600. A stale socket left by a dead server is removed first; the production core decides that it is stale by holding core-owner.lock, which this spike does not model.
func Listen(path string) (net.Listener, error) {
	if len(path) > maxSunPath {
		return nil, fmt.Errorf("ipc: socket path is %d bytes, the limit on this platform is %d: %s", len(path), maxSunPath, path)
	}
	dir := filepath.Dir(path)
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || int(st.Uid) != os.Geteuid() {
		return nil, fmt.Errorf("ipc: %s is not a directory owned by uid %d", dir, os.Geteuid())
	}
	if info.Mode().Perm() != 0o700 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return nil, err
		}
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

// Dial connects to the socket at path.
func Dial(path string) (net.Conn, error) {
	return net.Dial("unix", path)
}

// CurrentIdentity is the identity a server allows by default: the effective uid.
func CurrentIdentity() (string, error) {
	return strconv.Itoa(os.Geteuid()), nil
}

// PeerIdentity reads the connecting process's effective uid from the kernel (getpeereid on macOS, SO_PEERCRED on Linux).
func PeerIdentity(c net.Conn) (string, error) {
	uc, ok := c.(*net.UnixConn)
	if !ok {
		return "", fmt.Errorf("ipc: %T is not a Unix socket", c)
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return "", err
	}
	var uid uint32
	var credErr error
	if err := raw.Control(func(fd uintptr) { uid, credErr = peerUID(int(fd)) }); err != nil {
		return "", err
	}
	if credErr != nil {
		return "", credErr
	}
	return strconv.FormatUint(uint64(uid), 10), nil
}
