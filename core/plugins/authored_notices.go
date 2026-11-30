package plugins

import (
	"path/filepath"
	"strings"

	"msime/core/base/storage"
)

// ReadAuthoredNotices 检查整个旧目录后保留可读说明；无效目录不保留任何文件。
// root 由安装层在持锁时打开，Unix 上不再通过路径重开根目录。
func ReadAuthoredNotices(root *storage.Directory, kind Kind, id string) map[string][]byte {
	result := make(map[string][]byte)
	parent, err := root.OpenDirectory(string(kind))
	if err != nil {
		return result
	}
	defer parent.Close()
	directory, err := parent.OpenDirectory(id)
	if err != nil {
		return result
	}
	defer directory.Close()
	files, err := listInstalledFiles(directory)
	if err != nil {
		return result
	}
	for name, size := range files {
		extension := strings.ToLower(filepath.Ext(name))
		if (extension == ".txt" || extension == ".md") && size <= 64*1024 {
			if data, err := readInstalledFile(directory, name, 64*1024); err == nil {
				result[name] = data
			}
		}
	}
	return result
}
