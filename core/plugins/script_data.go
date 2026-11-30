package plugins

import (
	"errors"
	"io/fs"
	"math"
	"os"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/text"
)

const ScriptDataDirectory = "script-data"
const MaxScriptStorageBytes = 64 * 1024

func scriptStorageSize(root, id string) uint64 {
	path := pathtrust.Join(pathtrust.Join(root, ScriptDataDirectory), id+".bin")
	if !text.SafeID(id) || storage.RejectSymlink(path) != nil {
		return 0
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxScriptStorageBytes {
		return 0
	}
	return uint64(info.Size())
}

// ClearScriptData 在调用方持有 packs.lock 与进程锁时删数据并推进代次。
// 未知格式的设置文件不改写，但仍删除持久数据；卸载还可清空值。
func ClearScriptData(root *storage.Directory, id string, keepValues bool) (uint64, error) {
	if !text.SafeID(id) {
		return 0, scriptGrantInvalid("插件 id 无效")
	}
	directory, err := root.OpenDirectory(ScriptDataDirectory)
	if err == nil {
		defer directory.Close()
		info, statErr := directory.StatEntry(id + ".bin")
		if statErr == nil && info.Type.IsDir() {
			return 0, errors.New("script storage is a directory")
		}
		err = directory.RemoveFile(id + ".bin")
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	document, unknown := loadScriptSettings(root)
	if unknown {
		return 0, nil
	}
	entry := document.Plugins[id]
	if entry.StorageEpoch < math.MaxUint64 {
		entry.StorageEpoch++
	}
	if !keepValues || entry.Values == nil {
		entry.Values = make(map[string]any)
	}
	document.Plugins[id] = entry
	document.Revision = min(document.Revision+1, MaxScriptRevision-1)
	if err := writeScriptSettings(root, document); err != nil {
		return 0, err
	}
	return entry.StorageEpoch, nil
}
