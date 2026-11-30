// Package storage is the Go port of the private-file storage of crates/client-base (storage.rs and the opening half of file_lock.rs): private directories (0700) and files (0600), writes staged in a temporary file, synced and then renamed into place (renameat2 RENAME_NOREPLACE with a hard-link fallback when nothing may be replaced), directory walks that never follow a symbolic link the system did not make, and the regular-file and single-link checks on every file it opens. The rules, file modes and temporary names are the Rust crate's, so a Go and a Rust writer can share the same directories during the transition (design section 4.1).
//
// On Unix a Directory is an opened directory and everything done through it stays bound to that directory even if its path is replaced later. Elsewhere it is a path that was checked to be a real directory, as in the Rust crate.
package storage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"msime/core/base/pathtrust"
)

var (
	// ErrSymlinkDirectory is returned when the path of a private directory is itself a symbolic link the system did not make.
	ErrSymlinkDirectory = errors.New("private directory path is a symbolic link")
	// ErrNotDirectory is returned when a level of a private directory path is not a directory.
	ErrNotDirectory = errors.New("private directory path contains a non-directory")
	// ErrNotRegular is returned when a private file is not a regular file, or has more than one hard link where that is not trusted.
	ErrNotRegular = errors.New("private input is not a regular file with a trusted link count")
	// ErrNotLockFile is returned when a lock file is not a regular file with a single link.
	ErrNotLockFile = errors.New("lock file is not a single-link regular file")
	// ErrNoName is returned for a path without a file name.
	ErrNoName = errors.New("private file has no name")
	// ErrSymlinkAncestor is returned by CreateDirectoryAndCheck when a missing directory would be created below a symbolic link.
	ErrSymlinkAncestor = errors.New("storage path has a symbolic-link ancestor")
	// ErrUnsupportedPrefix is returned for a path with a Windows prefix on Unix.
	ErrUnsupportedPrefix = errors.New("directory path has an unsupported prefix")
)

// RejectSymlink refuses a symbolic link anywhere on path before a storage operation would follow it. The system links every app's storage passes through are the ones package pathtrust lists.
func RejectSymlink(path string) error {
	return pathtrust.RejectSymlinkedComponents(path)
}

// CreateDirectoryAndCheck creates path and its missing parents and reports whether path itself is a real directory.
//
// os.MkdirAll follows an existing symbolic link, while storage roots must stay inside the path the host supplied; the final Lstat lets callers reject that case without changing the I/O errors of either operation.
func CreateDirectoryAndCheck(path string) (bool, error) {
	if err := RejectSymlink(path); err != nil {
		return false, err
	}
	// When the directory is new, the nearest existing ancestor is inspected before MkdirAll fills in the missing levels; otherwise a symbolic link in that gap would be followed and the new storage created elsewhere.
	current := path
	for {
		info, err := os.Lstat(current)
		if err == nil && info.Mode()&fs.ModeSymlink != 0 {
			if pathtrust.IsTrustedSystemAlias(current) {
				break
			}
			return false, &fs.PathError{Op: "create directory", Path: path, Err: ErrSymlinkAncestor}
		}
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
		parent, ok := pathtrust.Parent(current)
		if !ok || pathtrust.Same(parent, current) {
			break
		}
		current = parent
	}
	if err := os.MkdirAll(path, 0o777); err != nil {
		return false, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

// replaceRetryDelays are the waits before each retry after replacing a target failed on Windows, 950 ms in all. An ordinary hold lasts a few milliseconds and the first retries get through; after the first failure at most seven more attempts are made.
var replaceRetryDelays = [...]time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 40 * time.Millisecond, 80 * time.Millisecond, 160 * time.Millisecond, 320 * time.Millisecond, 320 * time.Millisecond}

// isTransientReplaceError reports whether replacing failed because someone briefly holds the target open: Windows' ERROR_ACCESS_DENIED (5), ERROR_SHARING_VIOLATION (32) and ERROR_LOCK_VIOLATION (33). Access denied can also be a real lack of permission, which retrying only reports about a second later. These are Windows error numbers and are only acted on there; tests build errors with the same numbers on every platform to drive the retry loop.
func isTransientReplaceError(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	return errno == 5 || errno == 32 || errno == 33
}

// retryTransientReplace calls replace until it succeeds, fails with an error that is not a brief hold, or the retries in replaceRetryDelays run out; it returns the last result. It waits through sleep so tests need not sleep.
func retryTransientReplace(replace func() error, sleep func(time.Duration)) error {
	for _, delay := range replaceRetryDelays {
		err := replace()
		if err == nil || !isTransientReplaceError(err) {
			return err
		}
		sleep(delay)
	}
	return replace()
}

// NewStagedFile 创建一个私有暂存文件。
func NewStagedFile(directory *Directory) (*StagedFile, error) {
	return newStagedFile(directory, temporaryName())
}

// NewNamedStagedFile 创建一个独占的私有暂存文件，调用方可以识别上次异常退出留下的文件。
func NewNamedStagedFile(directory *Directory, name string) (*StagedFile, error) {
	if filename, ok := pathtrust.FileName(name); !ok || filename != name || !filepath.IsLocal(name) {
		return nil, &fs.PathError{Op: "stage", Path: name, Err: fs.ErrInvalid}
	}
	return newStagedFile(directory, name)
}
