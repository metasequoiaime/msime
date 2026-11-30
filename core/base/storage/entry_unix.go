//go:build unix

package storage

import (
	"io/fs"

	"golang.org/x/sys/unix"
)

// StatEntry 相对于已打开的目录读取元数据，最终路径是链接时返回链接本身。
func (d *Directory) StatEntry(name string) (EntryInfo, error) {
	var status unix.Stat_t
	err := d.control(func(fd int) error {
		return wrap("fstatat", name, unix.Fstatat(fd, name, &status, unix.AT_SYMLINK_NOFOLLOW))
	})
	if err != nil {
		return EntryInfo{}, err
	}
	var kind fs.FileMode
	switch status.Mode & unix.S_IFMT {
	case unix.S_IFREG:
	case unix.S_IFDIR:
		kind = fs.ModeDir
	case unix.S_IFLNK:
		kind = fs.ModeSymlink
	case unix.S_IFIFO:
		kind = fs.ModeNamedPipe
	case unix.S_IFSOCK:
		kind = fs.ModeSocket
	case unix.S_IFCHR:
		kind = fs.ModeDevice | fs.ModeCharDevice
	case unix.S_IFBLK:
		kind = fs.ModeDevice
	default:
		kind = fs.ModeIrregular
	}
	return EntryInfo{Type: kind, Size: status.Size}, nil
}
