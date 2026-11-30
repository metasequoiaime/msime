package ipc

import "golang.org/x/sys/unix"

// maxSunPath is the longest path Go accepts on macOS: sun_path is 104 bytes and syscall.SockaddrUnix keeps one for the NUL.
const maxSunPath = 103

// peerUID is getpeereid(3): LOCAL_PEERCRED returns the peer's credentials as they were at connect(2).
func peerUID(fd int) (uint32, error) {
	cred, err := unix.GetsockoptXucred(fd, unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return 0, err
	}
	return cred.Uid, nil
}
