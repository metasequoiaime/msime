package plugins

import (
	"errors"
	"io/fs"
	"os"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

// loadScriptForGrant 读取哈希和模块，但不编译；授权先比较页面哈希，再校验模块。常规用户包读取绑定已锁定的根目录，父目录仅可搜索时安全打开最终包目录。
func loadScriptForGrant(root *storage.Directory, official, id string) (*Package, error) {
	var parent *storage.Directory
	var err error
	if IsOfficial(Script, id) {
		if official == "" {
			return nil, invalid("内置插件包不可用")
		}
		path := pathtrust.Join(official, string(Script))
		if storage.RejectSymlink(path) != nil {
			return nil, invalid("插件所在目录是符号链接")
		}
		parent, err = storage.OpenPrivateDirectory(path)
	} else {
		if info, statErr := root.StatEntry(string(Script)); statErr == nil && info.Type&fs.ModeSymlink != 0 {
			return nil, invalid("插件所在目录是符号链接")
		}
		parent, err = root.OpenDirectory(string(Script))
	}
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			selected := root.Name()
			if IsOfficial(Script, id) {
				selected = official
			}
			// 已知 id 的加载只需父目录可搜索；完整路径打开仍逐层拒绝链接，内容绑定最终包目录。
			path := pathtrust.Join(pathtrust.Join(selected, string(Script)), id)
			info, statErr := os.Lstat(path)
			if statErr != nil {
				return nil, invalid("插件文件夹不存在")
			}
			if !info.IsDir() {
				return nil, invalid("不是插件文件夹")
			}
			directory, openErr := storage.OpenPrivateDirectory(path)
			if openErr != nil {
				return nil, invalid("插件文件夹无法读取")
			}
			defer directory.Close()
			return loadScriptDirectoryForGrant(directory, id)
		}
		return nil, invalid("插件文件夹不存在")
	}
	defer parent.Close()
	info, err := parent.StatEntry(id)
	if err != nil {
		return nil, invalid("插件文件夹不存在")
	}
	if !info.Type.IsDir() {
		return nil, invalid("不是插件文件夹")
	}
	directory, err := parent.OpenDirectory(id)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return nil, invalid("插件文件夹无法读取")
		}
		return nil, invalid("插件指向了所在目录之外")
	}
	defer directory.Close()
	return loadScriptDirectoryForGrant(directory, id)
}

func loadScriptDirectoryForGrant(directory *storage.Directory, id string) (*Package, error) {
	pack, err := readInstalledManifest(directory)
	if err != nil {
		return nil, err
	}
	if pack.Kind == Script {
		err = readScriptForGrant(directory, pack)
	} else {
		err = readInstalledData(directory, pack)
	}
	if err != nil {
		return nil, err
	}
	if pack.ID != id {
		return nil, invalid("plugin.toml 里的 id 与文件夹名不一致")
	}
	if pack.Kind != Script {
		return nil, invalid("plugin.toml 里的 kind 与所在目录不一致")
	}
	return pack, nil
}

func readScriptForGrant(directory *storage.Directory, pack *Package) error {
	for i, file := range packageDataFiles(Script, pack.Summary) {
		bytes, err := readInstalledFile(directory, file.name, uint64(file.maximum))
		if err != nil {
			return invalid(file.name + " 无法读取或太大")
		}
		if i != 0 && len(bytes) == 0 {
			return invalid(file.name + " 为空或太大")
		}
		pack.Files[file.name] = bytes
	}
	return finishScriptSnapshot(pack)
}
