//go:build linux && !android

package ipc

import (
	"golang.org/x/sys/unix"
	"net"
	"os"
)

func authenticatePeer(conn net.Conn) error {
	socket, ok := conn.(*net.UnixConn)
	if !ok {
		return ErrPeer
	}
	raw, err := socket.SyscallConn()
	if err != nil {
		return err
	}
	var peerErr error
	err = raw.Control(func(fd uintptr) {
		cred, err := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		peerErr = err
		if err == nil && cred.Uid != uint32(os.Geteuid()) {
			peerErr = ErrPeer
		}
	})
	if err != nil {
		return err
	}
	return peerErr
}
