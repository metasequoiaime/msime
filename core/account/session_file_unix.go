//go:build unix

package account

import (
	"io/fs"
	"os"
	"syscall"
)

func tightenSessionDirectory(path string, info fs.FileInfo) error {
	if info.Mode().Perm()&0o077 != 0 {
		return os.Chmod(path, 0o700)
	}
	return nil
}

func trustedSessionFile(file, directory fs.FileInfo) bool {
	return file.Mode().Perm()&0o077 == 0 && file.Sys().(*syscall.Stat_t).Uid == directory.Sys().(*syscall.Stat_t).Uid
}
