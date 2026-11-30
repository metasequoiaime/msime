//go:build unix

package storage

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// CopyRegularFileAt 仅供数据目录迁移在未发布的 staging 树中复制二进制文件：两个目录均绑定已打开的句柄，源不跟随链接且仅接受普通文件（硬链接按原 Rust copy_entry_at 接受），目标直接以 O_EXCL 创建，不覆盖既有条目，不使用 JSON/私有文档的临时发布协议。调用方必须持有引擎维护租约；本函数不解释内容、不打开数据库连接或取得文件锁。
func CopyRegularFileAt(source *Directory, sourceName string, destination *Directory, destinationName string) error {
	var input *os.File
	err := source.control(func(fd int) error {
		opened, err := unix.Openat(fd, sourceName, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
		if err != nil {
			return wrap("openat", sourceName, err)
		}
		input = newFile(opened, sourceName)
		return nil
	})
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return wrap("copy", sourceName, ErrNotRegular)
	}
	var output *os.File
	err = destination.control(func(fd int) error {
		opened, err := unix.Openat(fd, destinationName, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0600)
		if err != nil {
			return wrap("openat", destinationName, err)
		}
		output = newFile(opened, destinationName)
		return nil
	})
	if err != nil {
		return err
	}
	defer output.Close()
	if _, err := io.Copy(output, input); err != nil {
		return err
	}
	if err := output.Chmod(info.Mode()); err != nil {
		return err
	}
	return output.Sync()
}
