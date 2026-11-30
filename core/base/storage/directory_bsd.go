//go:build unix && !darwin && !linux

package storage

import "golang.org/x/sys/unix"

// searchFlags: without O_PATH the ancestors are opened like the directory itself.
const searchFlags = directoryFlags

// renameNoReplace is not wired in here; publishNoReplace falls back to a hard link.
func renameNoReplace(fd int, from, to string) error {
	return unix.ENOSYS
}
