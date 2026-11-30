//go:build darwin || ios

package account

import "golang.org/x/sys/unix"

func moveSessionIfAbsent(source, destination string) error {
	return unix.RenameatxNp(unix.AT_FDCWD, source, unix.AT_FDCWD, destination, unix.RENAME_EXCL)
}
