//go:build unix

package docfile

import (
	"errors"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"msime/core/base/storage"
)

// isReadOnlyFileSystem is std::io::ErrorKind::ReadOnlyFilesystem on Unix: EROFS.
func isReadOnlyFileSystem(err error) bool {
	return errors.Is(err, unix.EROFS)
}

// replaceDocument is the Unix half of atomic_write (preferences.rs:5879-5891): the document is published through its opened directory with storage's private temporary file, sync and rename, so a directory replaced by a symbolic link in the meantime is not written through.
func replaceDocument(directory, path string, contents []byte) error {
	opened, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return err
	}
	defer opened.Close()
	return opened.WriteFile(DocumentName, contents)
}

// sweepStaleTemporaries is the Unix sweep (preferences.rs:5917-5958): every entry is opened through the opened directory without following a symbolic link, and only a regular file is judged by its modification time and unlinked there.
func sweepStaleTemporaries(directory string, now time.Time) {
	opened, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return
	}
	defer opened.Close()
	names, err := opened.ReadNames()
	if err != nil {
		return
	}
	conn, err := opened.File().SyscallConn()
	if err != nil {
		return
	}
	for _, name := range names {
		if !strings.HasPrefix(name, stagedWritePrefix) {
			continue
		}
		var abandoned bool
		if err := conn.Control(func(fd uintptr) { abandoned = isAbandonedEntry(int(fd), name, now) }); err != nil {
			return
		}
		if abandoned {
			opened.RemoveFile(name)
		}
	}
}

// isAbandonedEntry opens name below directory as the Rust sweep does (read-only, no symbolic link, no blocking on a FIFO), so an entry it cannot open is left alone, and reports whether it is a regular file old enough to remove.
func isAbandonedEntry(directory int, name string, now time.Time) bool {
	fd, err := unix.Openat(directory, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	// O_NONBLOCK only kept the open from blocking on a FIFO; cleared, the descriptor is an ordinary file for os.
	unix.SetNonblock(fd, false)
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return isAbandoned(info.ModTime(), now)
}
