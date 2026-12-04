//go:build unix

package account

import (
	"io/fs"
	"os"
	"runtime"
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

func trustedPublishedSessionFile(file, directory fs.FileInfo) bool {
	if runtime.GOOS == "ohos" {
		return file.Mode().Perm()&0o007 == 0 && file.Sys().(*syscall.Stat_t).Uid == uint32(os.Geteuid())
	}
	return trustedSessionFile(file, directory)
}
