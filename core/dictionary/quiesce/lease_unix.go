//go:build unix

package quiesce

import (
	"errors"
	"io/fs"
	"os"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

// leaseFiles is what a Unix lease keeps open: the user data directory, so every later step stays bound to the directory that was opened even if its path is replaced, and the lease lock opened below it (quiesce.rs:143-146).
type leaseFiles struct {
	directory *storage.Directory
	lock      *os.File
}

// openLeaseDirectory refuses a symbolic link on the way to path and opens it (open_lease_directory, quiesce.rs:61-65).
func openLeaseDirectory(path string) (*storage.Directory, error) {
	if err := storage.RejectSymlink(path); err != nil {
		return nil, err
	}
	return storage.OpenPrivateDirectory(path)
}

// openLeaseLockAt opens or creates (0600) the lease lock below directory, refusing anything but a single-link regular file (open_lease_lock_at, quiesce.rs:93-126). APFS can briefly answer ENOENT to a second openat while another thread creates the file, so that is retried a bounded number of times; a really missing directory or an invalid lock still fails promptly.
func openLeaseLockAt(directory *storage.Directory) (*os.File, error) {
	for attempts := 0; ; attempts++ {
		lock, err := directory.OpenLockFile(LeaseLockName)
		if err == nil {
			return lock, nil
		}
		if !errors.Is(err, unix.ENOENT) || attempts >= staleLockOpenRetries {
			return nil, err
		}
		time.Sleep(time.Millisecond)
	}
}

func openLeaseFiles(userData string) (leaseFiles, error) {
	directory, err := openLeaseDirectory(userData)
	if err != nil {
		return leaseFiles{}, err
	}
	lock, err := openLeaseLockAt(directory)
	if err != nil {
		directory.Close()
		return leaseFiles{}, err
	}
	return leaseFiles{directory: directory, lock: lock}, nil
}

// lockExclusive waits for the exclusive lock on the lease lock this lease holds open; unlock gives it back without closing the file (quiesce.rs:178-186 and 278-282).
func (f *leaseFiles) lockExclusive(string) (func() error, error) {
	if err := filelock.LockExclusive(f.lock); err != nil {
		return nil, err
	}
	return func() error { return filelock.Unlock(f.lock) }, nil
}

// createStaged creates the staged file name below the opened directory with O_EXCL and O_NOFOLLOW, mode 0600, so an existing file of that name, a link included, is never written through (quiesce.rs:213-227).
func (f *leaseFiles) createStaged(_ string, name string) (*os.File, error) {
	conn, err := f.directory.File().SyscallConn()
	if err != nil {
		return nil, err
	}
	fd := -1
	var openErr error
	if err := conn.Control(func(directory uintptr) {
		fd, openErr = unix.Openat(int(directory), name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0o600)
	}); err != nil {
		return nil, err
	}
	if openErr != nil {
		return nil, &fs.PathError{Op: "openat", Path: name, Err: openErr}
	}
	// O_NONBLOCK only kept the open from blocking on a FIFO; the file is an ordinary blocking file from here on.
	if err := unix.SetNonblock(fd, false); err != nil {
		unix.Close(fd)
		return nil, &fs.PathError{Op: "fcntl", Path: name, Err: err}
	}
	return os.NewFile(uintptr(fd), name), nil
}

func (f *leaseFiles) removeStaged(_ string, name string) {
	_ = f.directory.RemoveFile(name)
}

// renameStaged renames the staged file over the lease within the opened directory (renameat, quiesce.rs:241-244).
func (f *leaseFiles) renameStaged(_ string, name string, _ string) error {
	return storage.Rename(f.directory, name, f.directory, LeaseName)
}

func (f *leaseFiles) readCurrent(string) (string, error) {
	return readLeaseAt(f.directory, LeaseName)
}

func (f *leaseFiles) removeCurrent(string) {
	_ = f.directory.RemoveFile(LeaseName)
}

func (f *leaseFiles) close() {
	f.lock.Close()
	f.directory.Close()
}

var (
	errLeaseNotSingleLink = errors.New("lease is not a single-link regular file")
	errLeaseTooLarge      = errors.New("lease exceeds its bound")
	errLeaseNotUTF8       = errors.New("lease is not UTF-8")
)

// readLeaseAt reads the lease name below directory without following a link, refusing anything but a single-link regular file and anything above maxLeaseBytes or not UTF-8 (read_lease_at, quiesce.rs:67-91).
func readLeaseAt(directory *storage.Directory, name string) (string, error) {
	file, err := directory.OpenFile(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	// storage accepts a multi-link file below a trusted directory for reading; the lease never is one.
	if single, err := storage.HasSingleLink(file); err != nil || !single {
		if err == nil {
			err = &fs.PathError{Op: "open", Path: name, Err: errLeaseNotSingleLink}
		}
		return "", err
	}
	data, err := boundedio.ReadBoundedFile(file, maxLeaseBytes, func() error { return errLeaseTooLarge })
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", errLeaseNotUTF8
	}
	return string(data), nil
}

// Live reports whether the lease below userData asks the hosts to let go now, read the way the Linux and macOS hosts read it (dictionary_quiesced, platforms/common/DictionaryQuiesceLease.h:49-69): an absolute userData, no symbolic link on the way to the lease, the lease a single-link regular file opened without following a link, one read of at most 31 bytes, and LeaseLive on what was read.
//
// The path check is package pathtrust's, which trusts only the system links it lists; the C++ check accepts any one link above the first real directory (DictionaryQuiesceLease.h:23-46).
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
	if single, err := storage.HasSingleLink(file); err != nil || !single {
		return false
	}
	var buffer [liveReadBytes]byte
	count, _ := file.Read(buffer[:])
	if count <= 0 {
		return false
	}
	return LeaseLive(buffer[:count], now.UnixMilli())
}
