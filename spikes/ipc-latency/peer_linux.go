package ipc

import "golang.org/x/sys/unix"

// maxSunPath is the longest path Go can bind on Linux. sun_path is 108 bytes and the kernel would take a path that fills it, but syscall.SockaddrUnix always counts a NUL in the address length, so 108 bytes gives a socklen of 111 and bind(2) answers EINVAL (measured in the Linux container).
const maxSunPath = 107

// peerUID reads SO_PEERCRED, the peer's effective uid at connect(2).
func peerUID(fd int) (uint32, error) {
	cred, err := unix.GetsockoptUcred(fd, unix.SOL_SOCKET, unix.SO_PEERCRED)
	if err != nil {
		return 0, err
	}
	return cred.Uid, nil
}
