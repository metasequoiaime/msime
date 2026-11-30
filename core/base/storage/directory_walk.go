//go:build unix && !darwin

package storage

import (
	"io/fs"

	"golang.org/x/sys/unix"

	"msime/core/base/pathtrust"
)

// openPrivateDirectoryFD opens a private directory level by level, refusing every symbolic link on the way except the system links pathtrust trusts.
//
// The ancestors only need search permission (x). Android gives apps x but not r on /data and /data/user, so opening every level O_RDONLY would fail with EACCES before reaching the app's own directory. Linux and Android therefore open the ancestors with O_PATH, which needs only search permission while O_NOFOLLOW still refuses links, and reopen the directory itself with directoryFlags at the end, so the caller gets the same descriptor as before.
func openPrivateDirectoryFD(path string) (int, error) {
	if info, err := lstat(path); err == nil && info.Mode&unix.S_IFMT == unix.S_IFLNK && !pathtrust.IsTrustedSystemAlias(path) {
		return -1, &fs.PathError{Op: "open", Path: path, Err: ErrSymlinkDirectory}
	}
	start := "."
	if pathtrust.IsAbs(path) {
		start = "/"
	}
	directory, err := unix.Open(start, searchFlags, 0)
	if err != nil {
		return -1, wrap("open", start, err)
	}
	logical := start
	for _, part := range pathtrust.Components(path) {
		switch part.Kind {
		case pathtrust.Prefix:
			unix.Close(directory)
			return -1, &fs.PathError{Op: "open", Path: path, Err: ErrUnsupportedPrefix}
		case pathtrust.RootDir, pathtrust.CurDir:
			continue
		case pathtrust.ParentDir:
			next, err := unix.Openat(directory, "..", searchFlags, 0)
			unix.Close(directory)
			if err != nil {
				return -1, wrap("openat", logical, err)
			}
			directory = next
			if parent, ok := pathtrust.Parent(logical); ok {
				logical = parent
			}
		case pathtrust.Normal:
			logical = pathtrust.Join(logical, part.Name)
			next, err := openLevel(directory, part.Name, logical)
			unix.Close(directory)
			if err != nil {
				return -1, err
			}
			directory = next
		}
	}
	fd, err := unix.Openat(directory, ".", directoryFlags, 0)
	unix.Close(directory)
	return fd, wrap("openat", path, err)
}

func openLevel(directory int, name, logical string) (int, error) {
	var status unix.Stat_t
	if err := unix.Fstatat(directory, name, &status, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return -1, wrap("fstatat", logical, err)
	}
	if status.Mode&unix.S_IFMT != unix.S_IFDIR && !pathtrust.IsTrustedSystemAlias(logical) {
		return -1, &fs.PathError{Op: "open", Path: logical, Err: ErrNotDirectory}
	}
	next, err := unix.Openat(directory, name, searchFlags, 0)
	if (err == unix.ELOOP || err == unix.ENOTDIR) && pathtrust.IsTrustedSystemAlias(logical) {
		next, err = unix.Openat(directory, name, searchFlags&^unix.O_NOFOLLOW, 0)
	}
	if err != nil {
		return -1, wrap("openat", logical, err)
	}
	if err := unix.Fstat(next, &status); err != nil {
		unix.Close(next)
		return -1, wrap("fstat", logical, err)
	}
	if status.Mode&unix.S_IFMT != unix.S_IFDIR {
		unix.Close(next)
		return -1, &fs.PathError{Op: "open", Path: logical, Err: ErrNotDirectory}
	}
	return next, nil
}

func lstat(path string) (unix.Stat_t, error) {
	var status unix.Stat_t
	err := unix.Lstat(path, &status)
	return status, err
}
