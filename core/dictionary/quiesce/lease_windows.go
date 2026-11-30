//go:build windows

package quiesce

import (
	"errors"
	"os"
	"time"
	"unicode/utf8"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

// leaseFiles keeps nothing open on Windows: there is no openat family to bind to, so every step works on the paths again, as the Rust code does outside Unix (quiesce.rs:128-132, 180-181, 207-253 and 283-288).
type leaseFiles struct{}

func openLeaseFiles(string) (leaseFiles, error) {
	return leaseFiles{}, nil
}

// lockExclusive opens the lease lock beside path and waits for its exclusive lock; unlock closes it, which gives the lock back (quiesce.rs:128-132 and 180-187).
func (leaseFiles) lockExclusive(path string) (func() error, error) {
	parent, _ := pathtrust.Parent(path)
	lock, err := storage.OpenPrivateLockFile(pathtrust.Join(parent, LeaseLockName))
	if err != nil {
		return nil, err
	}
	scoped, err := filelock.Exclusive(lock)
	if err != nil {
		return nil, err
	}
	return func() error {
		// Rust drops the lock file without reporting anything (quiesce.rs:186-187).
		_ = scoped.Release()
		return nil
	}, nil
}

// createStaged creates the staged file, which must not exist yet (create_new, quiesce.rs:207-212 and 229).
func (leaseFiles) createStaged(path string, _ string) (*os.File, error) {
	return storage.CreatePrivateFile(path)
}

func (leaseFiles) removeStaged(path string, _ string) {
	_ = storage.RemovePrivateFile(path)
}

// renameStaged moves the staged file over the lease (std::fs::rename, quiesce.rs:245-246). storage's move also waits out a target another process briefly holds open, which Rust's rename does not.
func (leaseFiles) renameStaged(staged string, _ string, path string) error {
	return storage.PersistReplacing(staged, path)
}

func (leaseFiles) readCurrent(path string) (string, error) {
	return readLease(path)
}

func (leaseFiles) removeCurrent(path string) {
	_ = storage.RemovePrivateFile(path)
}

func (leaseFiles) close() {}

var (
	errLeaseTooLarge = errors.New("lease exceeds its bound")
	errLeaseNotUTF8  = errors.New("lease is not UTF-8")
)

// readLease reads the lease at path, refusing a link on the way, anything but a single-link regular file and anything above maxLeaseBytes or not UTF-8 (read_lease, quiesce.rs:39-59).
func readLease(path string) (string, error) {
	if err := storage.RejectSymlink(path); err != nil {
		return "", err
	}
	file, err := storage.OpenPrivateFile(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFile(file, maxLeaseBytes, func() error { return errLeaseTooLarge })
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", errLeaseNotUTF8
	}
	return string(data), nil
}

// Live reports whether the lease below userData asks the TIP to let go now, read the way the Windows TIP reads it (dictionary_quiesced, platforms/windows/common/DictionaryQuiesceLease.h:13-22): an absolute userData, no link or junction on the way, a single-link regular file opened without following a reparse point, at most 256 bytes, and LeaseLive on them.
func Live(userData string, now time.Time) bool {
	if !pathtrust.IsAbs(userData) {
		return false
	}
	lease := pathtrust.Join(userData, LeaseName)
	if storage.RejectSymlink(lease) != nil {
		return false
	}
	file, err := storage.OpenPrivateFile(lease)
	if err != nil {
		return false
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFile(file, windowsLiveReadBytes, func() error { return errLeaseTooLarge })
	if err != nil {
		return false
	}
	return LeaseLive(data, now.UnixMilli())
}
