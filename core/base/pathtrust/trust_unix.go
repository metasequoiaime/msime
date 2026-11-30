//go:build unix

package pathtrust

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// IsRootOnlyLink reports whether path is a symbolic link owned by root in a directory that is also owned by root and writable by neither group nor others. Only root can create, replace or remove such a link, so it cannot have been planted to redirect a user's storage. A link in a sticky world-writable directory such as /tmp is not trusted.
func IsRootOnlyLink(path string) bool {
	parent, ok := Parent(path)
	if !ok {
		return false
	}
	var link unix.Stat_t
	if unix.Lstat(path, &link) != nil || link.Mode&unix.S_IFMT != unix.S_IFLNK || link.Uid != 0 {
		return false
	}
	var directory unix.Stat_t
	if unix.Stat(parent, &directory) != nil {
		return false
	}
	return directory.Mode&unix.S_IFMT == unix.S_IFDIR && directory.Uid == 0 && directory.Mode&0o022 == 0
}

// MultiLinkIsTrusted reports whether a file opened read-only may still be read although it has more than one hard link.
//
// Refusing hard links guards against someone placing, in a directory we read, a link to an inode that lives elsewhere, so that we read a file that does not belong here as a resource or as private data. Placing such a link needs write access to the directory. So when the file's directory belongs to root or to the current user and is writable by neither group nor others, a multi-link file in it can only have been made by root or by the user, for example a package manager merging identical files into hard links (Nix store deduplication, ostree deployments) or a backup made with cp -al. That is allowed; everything else is refused.
//
// It is for read-only opens only. Writing a multi-link file changes the file at the other end of the link whatever the directory, and write paths keep requiring a single link.
//
// file is the already opened file and path the path it was opened with. The parent directory of path is opened, its owner and mode are checked, and the inode found under the name in that opened directory must be file's own, so the directory checked is the one holding the file in hand and not one swapped in after the check. Platforms without owners and mode bits, Windows among them, never trust.
func MultiLinkIsTrusted(file *os.File, path string) (bool, error) {
	parent, ok := Parent(path)
	name, named := FileName(path)
	if !ok || !named {
		return false, nil
	}
	if parent == "" {
		parent = "."
	}
	directory, err := openDirectory(parent)
	if err != nil {
		return false, err
	}
	defer unix.Close(directory)
	trusted, err := descriptorDirectoryIsTrusted(directory)
	if err != nil || !trusted {
		return false, err
	}
	var opened unix.Stat_t
	if err := fstatFile(file, &opened); err != nil {
		return false, err
	}
	device, inode, found, err := entryIdentity(directory, name)
	if err != nil {
		return false, err
	}
	return found && device == uint64(opened.Dev) && inode == uint64(opened.Ino), nil
}

// MultiLinkInDirectoryIsTrusted is MultiLinkIsTrusted for a file opened relative to directory (openat), so only that directory needs checking.
func MultiLinkInDirectoryIsTrusted(directory *os.File) (bool, error) {
	var status unix.Stat_t
	if err := fstatFile(directory, &status); err != nil {
		return false, err
	}
	return directoryIsTrusted(&status), nil
}

// MultiLinkPathIsTrusted is MultiLinkIsTrusted for callers that can only open a file by path (SQLite): the entry at path must be a regular file and its directory trusted. The caller opens the path again after this check, so compared with the handle-based check it leaves the same window the single-link check by path always had.
func MultiLinkPathIsTrusted(path string) (bool, error) {
	parent, ok := Parent(path)
	name, named := FileName(path)
	if !ok || !named {
		return false, nil
	}
	if parent == "" {
		parent = "."
	}
	directory, err := openDirectory(parent)
	if err != nil {
		return false, err
	}
	defer unix.Close(directory)
	trusted, err := descriptorDirectoryIsTrusted(directory)
	if err != nil || !trusted {
		return false, err
	}
	_, _, found, err := entryIdentity(directory, name)
	return found, err
}

// directoryIsTrusted: a directory owned by root or by the current user and writable by neither group nor others, so only root or the current user can place or replace files in it.
func directoryIsTrusted(status *unix.Stat_t) bool {
	return status.Mode&unix.S_IFMT == unix.S_IFDIR && ownerAndModeAreTrusted(status.Uid, uint32(status.Mode), uint32(unix.Geteuid()))
}

// ownerAndModeAreTrusted is the owner and mode rule of directoryIsTrusted on its own, so that a test can check an owner the test cannot create.
func ownerAndModeAreTrusted(owner, mode, effectiveUID uint32) bool {
	return (owner == 0 || owner == effectiveUID) && mode&0o022 == 0
}

func descriptorDirectoryIsTrusted(directory int) (bool, error) {
	var status unix.Stat_t
	if err := unix.Fstat(directory, &status); err != nil {
		return false, &fs.PathError{Op: "fstat", Err: err}
	}
	return directoryIsTrusted(&status), nil
}

func openDirectory(path string) (int, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return fd, nil
}

func fstatFile(file *os.File, status *unix.Stat_t) error {
	conn, err := file.SyscallConn()
	if err != nil {
		return err
	}
	var statErr error
	if err := conn.Control(func(fd uintptr) { statErr = unix.Fstat(int(fd), status) }); err != nil {
		return err
	}
	if statErr != nil {
		return &fs.PathError{Op: "fstat", Path: file.Name(), Err: statErr}
	}
	return nil
}

// entryIdentity returns the device and inode of the entry name in directory (not following a symbolic link) when it is a regular file; found is false when it is missing or not a regular file.
func entryIdentity(directory int, name string) (device, inode uint64, found bool, err error) {
	if strings.IndexByte(name, 0) >= 0 {
		return 0, 0, false, nil
	}
	var status unix.Stat_t
	if err := unix.Fstatat(directory, name, &status, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return 0, 0, false, nil
		}
		return 0, 0, false, &fs.PathError{Op: "fstatat", Path: name, Err: err}
	}
	if status.Mode&unix.S_IFMT != unix.S_IFREG {
		return 0, 0, false, nil
	}
	return uint64(status.Dev), uint64(status.Ino), true, nil
}
