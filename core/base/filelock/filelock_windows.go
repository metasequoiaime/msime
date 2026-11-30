package filelock

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/windows"
)

// The whole file, as Rust's std::fs::File::lock locks it: LockFileEx from offset 0 over u32::MAX low and u32::MAX high bytes. Go and Rust must lock the same range for their locks to conflict.
const (
	rangeLow  = ^uint32(0)
	rangeHigh = ^uint32(0)
)

// LockExclusive waits for the exclusive lock on file.
func LockExclusive(file *os.File) error {
	return lockFileEx(file, windows.LOCKFILE_EXCLUSIVE_LOCK)
}

// TryLockExclusive takes the exclusive lock on file without waiting. False is contention, not an I/O failure.
func TryLockExclusive(file *os.File) (bool, error) {
	return tryLockFileEx(file, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY)
}

// TryLockShared takes a shared lock on file without waiting; false means someone holds the exclusive lock.
func TryLockShared(file *os.File) (bool, error) {
	return tryLockFileEx(file, windows.LOCKFILE_FAIL_IMMEDIATELY)
}

// Unlock releases the lock held through file. Like Rust's std it unlocks twice, because a handle may hold both an exclusive and a shared lock on the range and each unlock releases one of them.
func Unlock(file *os.File) error {
	if err := withHandle(file, func(handle windows.Handle) error {
		return windows.UnlockFileEx(handle, 0, rangeLow, rangeHigh, new(windows.Overlapped))
	}); err != nil {
		return err
	}
	err := withHandle(file, func(handle windows.Handle) error {
		return windows.UnlockFileEx(handle, 0, rangeLow, rangeHigh, new(windows.Overlapped))
	})
	if errors.Is(err, windows.ERROR_NOT_LOCKED) {
		return nil
	}
	return err
}

func tryLockFileEx(file *os.File, flags uint32) (bool, error) {
	err := lockFileEx(file, flags)
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return err == nil, err
}

func lockFileEx(file *os.File, flags uint32) error {
	return withHandle(file, func(handle windows.Handle) error {
		return windows.LockFileEx(handle, flags, 0, rangeLow, rangeHigh, new(windows.Overlapped))
	})
}

func withHandle(file *os.File, call func(windows.Handle) error) error {
	conn, err := file.SyscallConn()
	if err != nil {
		return err
	}
	var callErr error
	if err := conn.Control(func(handle uintptr) { callErr = call(windows.Handle(handle)) }); err != nil {
		return err
	}
	if callErr != nil {
		return &fs.PathError{Op: "lock", Path: file.Name(), Err: callErr}
	}
	return nil
}
