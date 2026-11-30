package storage

import "io/fs"

// EntryInfo 只描述目录项本身，不打开文件或跟随链接。
type EntryInfo struct {
	Type fs.FileMode
	Size int64
}
