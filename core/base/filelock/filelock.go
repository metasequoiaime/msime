// Package filelock is the Go port of the locking half of crates/client-base/src/file_lock.rs. The lock is the one Rust's std::fs::File::lock takes, so a Go process and a Rust process exclude each other on the same lock file: flock(2) on Unix and Android (an exclusive or shared lock on the open file description), LockFileEx over the byte range 0 to 2^64-1 on Windows. Lock files are opened with package storage (OpenLockFile, OpenPrivateLockFile, Directory.OpenLockFile) under the same names the Rust code uses (design section 4.1).
package filelock

import (
	"os"
	"time"
)

// Scoped is a lock that was acquired on a file and is released with it. Release unlocks before closing, so a descriptor inherited or duplicated elsewhere cannot keep the lock past the scope.
type Scoped struct {
	file *os.File
}

// FromLocked takes over file, on which the caller already holds a lock (shared or exclusive); it takes no lock itself.
func FromLocked(file *os.File) *Scoped {
	return &Scoped{file: file}
}

// Exclusive waits for the exclusive lock on file. The Scoped owns file from then on; on failure file is closed.
func Exclusive(file *os.File) (*Scoped, error) {
	if err := LockExclusive(file); err != nil {
		file.Close()
		return nil, err
	}
	return &Scoped{file: file}, nil
}

// TryExclusive takes the exclusive lock on file without waiting. It returns nil and closes file when someone else holds the lock, and closes file on failure.
func TryExclusive(file *os.File) (*Scoped, error) {
	return adopt(file, TryLockExclusive)
}

// TryExclusiveWithGrace is TryExclusive with the short grace of TryLockExclusiveWithGrace.
func TryExclusiveWithGrace(file *os.File) (*Scoped, error) {
	return adopt(file, TryLockExclusiveWithGrace)
}

// TryShared takes a shared lock on file without waiting. It returns nil and closes file when someone holds the exclusive lock, and closes file on failure.
func TryShared(file *os.File) (*Scoped, error) {
	return adopt(file, TryLockShared)
}

func adopt(file *os.File, try func(*os.File) (bool, error)) (*Scoped, error) {
	locked, err := try(file)
	if err != nil || !locked {
		file.Close()
		return nil, err
	}
	return &Scoped{file: file}, nil
}

// File is the locked file, for reading and writing the lock file's own data. The caller must not unlock or close it.
func (s *Scoped) File() *os.File {
	return s.file
}

// Release unlocks and closes the file. It may be called more than once.
func (s *Scoped) Release() error {
	if s.file == nil {
		return nil
	}
	file := s.file
	s.file = nil
	err := Unlock(file)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

const (
	graceAttempts = 10
	graceInterval = 5 * time.Millisecond
)

// TryLockExclusiveWithGrace is TryLockExclusive with a short grace for a lock that was just released but is not yet free.
//
// flock belongs to the open file description, not to the process. A fork leaves the child holding copies of all the parent's descriptors until it execs, and the parent closing its file then does not unlock it: the lock goes when the last copy does. The window is milliseconds, but it is enough for another path to see a fleeting "held" that its caller takes for a real owner. Go opens everything close-on-exec, but the Rust processes sharing these locks start children of their own (provider entry points, the desktop panels), and the Rust test suite's snapshot queue tests turned red at random for exactly this reason.
//
// So contention is retried briefly before it is reported. The total wait is bounded: a lock another process really holds is still reported as false.
func TryLockExclusiveWithGrace(file *os.File) (bool, error) {
	for attempt := range graceAttempts {
		locked, err := TryLockExclusive(file)
		if err != nil || locked {
			return locked, err
		}
		if attempt+1 < graceAttempts {
			time.Sleep(graceInterval)
		}
	}
	return false, nil
}
