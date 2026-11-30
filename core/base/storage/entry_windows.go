package storage

import "os"

// StatEntry 延续 Windows 的路径目录模型，不跟随最终目录项的链接。
func (d *Directory) StatEntry(name string) (EntryInfo, error) {
	info, err := os.Lstat(d.join(name))
	if err != nil {
		return EntryInfo{}, err
	}
	return EntryInfo{Type: info.Mode().Type(), Size: info.Size()}, nil
}
