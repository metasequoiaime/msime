package storage

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"

	"msime/core/base/pathtrust"
)

// openPrivateDirectoryFD opens a private directory in one resolution instead of level by level. The iOS sandbox does not let an app open the ancestors of its containers for reading (/private/var/mobile/Containers/Shared/AppGroup and the like), so a level-by-level O_RDONLY walk fails with EPERM before it reaches the App Group container, and Darwin has no O_PATH. O_NOFOLLOW_ANY makes the kernel refuse a symbolic link on any level within that one resolution, which leaves no window between check and open just as the level-by-level O_NOFOLLOW walk does, and the resolution needs only search permission on the ancestors. A path through one of the system links pathtrust lists (/var, /tmp) is first rewritten to that link's one trusted target.
func openPrivateDirectoryFD(path string) (int, error) {
	if info, err := os.Lstat(path); err == nil && info.Mode()&fs.ModeSymlink != 0 && !pathtrust.IsTrustedSystemAlias(path) {
		return -1, &fs.PathError{Op: "open", Path: path, Err: ErrSymlinkDirectory}
	}
	const flags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW_ANY | unix.O_CLOEXEC | unix.O_NONBLOCK
	if path == "" {
		path = "."
	}
	fd, err := unix.Open(path, flags, 0)
	if !errors.Is(err, unix.ELOOP) {
		return fd, wrap("open", path, err)
	}
	resolved := ""
	for _, part := range pathtrust.Components(path) {
		resolved = pathtrust.Join(resolved, part.Name)
		if pathtrust.IsTrustedSystemAlias(resolved) {
			target, err := os.Readlink(resolved)
			if err != nil {
				return -1, err
			}
			parent, ok := pathtrust.Parent(resolved)
			if !ok {
				parent = "/"
			}
			resolved = pathtrust.Join(parent, target)
		}
	}
	if pathtrust.Same(resolved, path) {
		return -1, wrap("open", path, unix.ELOOP)
	}
	fd, err = unix.Open(resolved, flags, 0)
	return fd, wrap("open", resolved, err)
}

// renameNoReplace: Darwin's renameatx_np(RENAME_EXCL) is not used, as in the Rust crate, which publishes without replacing through a hard link on every Unix but Linux and Android; publishNoReplace falls back to that link.
func renameNoReplace(fd int, from, to string) error {
	return unix.ENOSYS
}
