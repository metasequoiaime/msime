//go:build (darwin && !ios) || (linux && !android)

package rust

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"

	"msime/core/base/storage"
)

func (r publicationRoot) openDirectory() (*storage.Directory, error) {
	if r.FD == nil || *r.FD < 0 {
		return nil, errors.New("missing snapshot directory descriptor")
	}
	// 宿主仍持有原描述符。Go 的移动和回滚都使用自己的副本。
	fd, err := unix.FcntlInt(uintptr(*r.FD), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), r.Path)
	directory, err := storage.DirectoryFromFile(file)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return directory, nil
}
