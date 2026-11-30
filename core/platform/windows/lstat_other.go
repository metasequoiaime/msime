//go:build !windows

package windows

import (
	"errors"
	"io/fs"
	"os"
)

// Outside Windows only the tests reach these helpers; they answer as Rust's std does on Unix, so the tests that ported the Rust module's see what the Rust tests saw.

// shellLstat is std::fs::symlink_metadata's file type on Unix.
func shellLstat(path string) (shellEntryKind, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, err
	}
	switch mode := info.Mode(); {
	case mode&fs.ModeSymlink != 0:
		return shellEntryLink, nil
	case mode.IsDir():
		return shellEntryDirectory, nil
	case mode.IsRegular():
		return shellEntryFile, nil
	}
	return shellEntryOther, nil
}

// shellIsNotFound is io::ErrorKind::NotFound on Unix: ENOENT.
func shellIsNotFound(err error) bool {
	return errors.Is(err, fs.ErrNotExist)
}

// shellAbsolute stands for std::path::absolute, which the callers only reach with an absolute path; the tests' paths are already in the form it returns, so it is returned as it is.
func shellAbsolute(path string) (string, error) {
	return path, nil
}
