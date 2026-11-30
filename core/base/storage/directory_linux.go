package storage

import "golang.org/x/sys/unix"

// searchFlags open the ancestors of a private directory with search permission only (O_PATH), see openPrivateDirectoryFD.
const searchFlags = unix.O_PATH | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC

// renameNoReplace is renameat2(RENAME_NOREPLACE): atomic, EEXIST when the target exists, EINVAL or ENOSYS where the file system or kernel lacks it.
func renameNoReplace(fd int, from, to string) error {
	return unix.Renameat2(fd, from, fd, to, unix.RENAME_NOREPLACE)
}
