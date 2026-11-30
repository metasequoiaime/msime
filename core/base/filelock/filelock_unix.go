//go:build unix

package filelock

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// LockExclusive waits for the exclusive flock on file.
func LockExclusive(file *os.File) error {
	return flock(file, unix.LOCK_EX)
}

// TryLockExclusive takes the exclusive flock on file without waiting. False is contention, not an I/O failure.
func TryLockExclusive(file *os.File) (bool, error) {
	return tryFlock(file, unix.LOCK_EX|unix.LOCK_NB)
}

// TryLockShared takes a shared flock on file without waiting; false means someone holds the exclusive lock.
func TryLockShared(file *os.File) (bool, error) {
	return tryFlock(file, unix.LOCK_SH|unix.LOCK_NB)
}

// Unlock releases the flock held through file.
func Unlock(file *os.File) error {
	return flock(file, unix.LOCK_UN)
}

func tryFlock(file *os.File, operation int) (bool, error) {
	err := flock(file, operation)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}

// flock works on the descriptor through SyscallConn so the file stays alive for the call and os does not switch it to blocking mode, which File.Fd would. An interrupted call is restarted.
func flock(file *os.File, operation int) error {
	conn, err := file.SyscallConn()
	if err != nil {
		return err
	}
	var lockErr error
	err = conn.Control(func(fd uintptr) {
		for {
			lockErr = unix.Flock(int(fd), operation)
			if lockErr != unix.EINTR {
				return
			}
		}
	})
	if err != nil {
		return err
	}
	if lockErr != nil {
		return &fs.PathError{Op: "flock", Path: file.Name(), Err: lockErr}
	}
	return nil
}
