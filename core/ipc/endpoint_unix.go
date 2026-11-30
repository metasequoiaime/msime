//go:build (darwin && !ios) || (linux && !android)

package ipc

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

func endpointDirectory(path string, create bool) (*storage.Directory, string, error) {
	if !pathtrust.IsAbs(path) || len(path) >= len(unix.RawSockaddrUnix{}.Path) {
		return nil, "", ErrProtocol
	}
	parent, ok := pathtrust.Parent(path)
	if !ok {
		return nil, "", ErrProtocol
	}
	name := filepath.Base(path)
	if name == "." || name == ".." || name == "/" || name == "core.lock" {
		return nil, "", ErrProtocol
	}
	directory, err := storage.OpenPrivateDirectory(parent)
	if create && errors.Is(err, os.ErrNotExist) {
		basePath, ok := pathtrust.Parent(parent)
		if !ok {
			return nil, "", err
		}
		base, openErr := storage.OpenPrivateDirectory(basePath)
		if openErr != nil {
			return nil, "", openErr
		}
		err = base.CreateDirectory(filepath.Base(parent))
		_ = base.Close()
		if err != nil && !errors.Is(err, os.ErrExist) {
			return nil, "", err
		}
		directory, err = storage.OpenPrivateDirectory(parent)
	}
	if err != nil {
		return nil, "", err
	}
	info, err := directory.Stat()
	if err != nil || info.Mode().Perm() != 0700 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		_ = directory.Close()
		return nil, "", ErrPeer
	}
	return directory, name, nil
}

// ListenUnix 创建当前用户的私有端点；独占锁在清理自身 socket 后释放，不删除链接、普通文件或仍在监听的端点。
func ListenUnix(path string) (*Listener, error) {
	directory, name, err := endpointDirectory(path, true)
	if err != nil {
		return nil, err
	}
	file, err := directory.OpenLockFile("core.lock")
	if err != nil {
		_ = directory.Close()
		return nil, err
	}
	lock, err := filelock.TryExclusive(file)
	if err != nil || lock == nil {
		_ = directory.Close()
		if err == nil {
			err = ErrInUse
		}
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = lock.Release()
			_ = directory.Close()
		}
	}()
	if info, statErr := os.Lstat(path); statErr == nil {
		if info.Mode()&os.ModeSocket == 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
			return nil, ErrInUse
		}
		probe, dialErr := net.DialTimeout("unix", path, 100*time.Millisecond)
		if dialErr == nil {
			_ = probe.Close()
			return nil, ErrInUse
		}
		if !errors.Is(dialErr, syscall.ECONNREFUSED) && !errors.Is(dialErr, os.ErrNotExist) {
			return nil, ErrInUse
		}
		if err := directory.RemoveFile(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return nil, statErr
	}
	base, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	base.SetUnlinkOnClose(false)
	if err = unix.Fchmodat(int(directory.File().Fd()), name, 0600, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		_ = base.Close()
		_ = directory.RemoveFile(name)
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		_ = base.Close()
		return nil, err
	}
	current, err := os.Stat(directory.Name())
	if err != nil {
		_ = base.Close()
		return nil, err
	}
	opened, err := directory.Stat()
	if err != nil || !os.SameFile(current, opened) {
		_ = base.Close()
		return nil, ErrPeer
	}
	listener := &Listener{base: base, authorize: authenticatePeer, cleanup: func() error {
		defer directory.Close()
		defer lock.Release()
		current, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if os.SameFile(info, current) {
			return directory.RemoveFile(name)
		}
		return nil
	}}
	ok = true
	return listener, nil
}

// DialUnix 在发送任何 RPC 之前核对文件权限和真实服务 uid，再完成版本握手。
func DialUnix(ctx context.Context, path string) (*Client, error) {
	directory, _, err := endpointDirectory(path, false)
	if err != nil {
		return nil, err
	}
	_ = directory.Close()
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSocket == 0 || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, ErrPeer
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		return nil, err
	}
	if err = authenticatePeer(conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return connect(ctx, conn)
}
