// Package owner elects the one process that runs the background schedulers of a state root (design section 3.3): only the holder of <state root>/run/core-owner.lock runs WebDAV, cloud sync, telemetry and statistics upload, update checks and resource pack downloads. The holder is msime-core on desktop (the settings app when the daemon is not running), the app while it is in the foreground on iOS, and the :core process on Android. The lock is the exclusive file lock of package filelock (flock on Unix and Android, LockFileEx on Windows), the same lock Rust's std::fs::File::lock takes.
//
// No Rust process knows this lock today: the Rust schedulers, such as the IMK WebDAV scheduler, keep running on their own and are not coordinated by it until they move to the Go core in P3. Nothing calls Acquire in P2 either; the package is the library the P3 schedulers will be wired through.
//
// The lock file is never removed, by Release or by anything else here: removing a lock file while another process has it open lets a third process create a new file under the same name and lock that one, so two processes would both believe they are the owner.
package owner

import (
	"errors"
	"io/fs"

	"msime/core/base/filelock"
	"msime/core/base/storage"
)

const (
	// RunDirectory is the private (0700) directory below the state root that holds the run-time lock files and sockets (design section 4.1 item 5).
	RunDirectory = "run"
	// LockName is the name of the owner lock file in RunDirectory.
	LockName = "core-owner.lock"
)

// Owner is a held core-owner.lock. The process that holds it runs the background schedulers of its state root until it calls Release or exits.
type Owner struct {
	lock *filelock.Scoped
}

// Acquire tries to become the owner of stateRoot without waiting. It creates stateRoot/run (0700) when it is missing and opens or creates run/core-owner.lock (0600) through package storage, refusing a symbolic link at the state root, at run and at the lock file, and a lock file that is not a regular file with a single link. The state root itself must already exist.
//
// held is false, with a nil Owner and a nil error, when another process (or another Acquire in this process) holds the lock; the caller then leaves the schedulers to that holder and may try again later. An error means the election could not be run at all.
func Acquire(stateRoot string) (owner *Owner, held bool, err error) {
	root, err := storage.OpenPrivateDirectory(stateRoot)
	if err != nil {
		return nil, false, err
	}
	defer root.Close()
	if err := root.CreateDirectory(RunDirectory); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, false, err
	}
	run, err := root.OpenDirectory(RunDirectory)
	if err != nil {
		return nil, false, err
	}
	defer run.Close()
	file, err := run.OpenLockFile(LockName)
	if err != nil {
		return nil, false, err
	}
	lock, err := filelock.TryExclusive(file)
	if err != nil {
		return nil, false, err
	}
	if lock == nil {
		return nil, false, nil
	}
	return &Owner{lock: lock}, true, nil
}

// Release gives up ownership: it unlocks and closes the lock file and leaves the file in place. It may be called more than once.
func (o *Owner) Release() error {
	return o.lock.Release()
}
