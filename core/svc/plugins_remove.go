package svc

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/plugins"
	"uuid"
)

const pluginPacksLock = plugins.PacksLockFile

func pluginsRemoveGo(stateRoot, kind, id string) []byte {
	pluginKind := plugins.Kind(kind)
	if !pluginKind.Supported() {
		return Err("invalid", nil)
	}
	if !text.SafeID(id) {
		return Err("plugin_invalid", map[string]string{"detail": "插件 id 无效"})
	}
	official := plugins.IsOfficial(pluginKind, id)
	if plugins.IsBuiltin(pluginKind, id) && !official {
		return Err("plugin_reserved", nil)
	}
	root := pathtrust.Join(stateRoot, "plugins")
	kindDirectory := pathtrust.Join(root, kind)
	if err := storage.RejectSymlink(kindDirectory); err != nil {
		return Err("plugin_storage", nil)
	}
	if _, err := os.Lstat(kindDirectory); err != nil {
		return OK(nil)
	}
	err := pluginsWithExistingRootWrite(root, func(directory *storage.Directory) error {
		if pluginKind == plugins.Script && !official {
			if err := plugins.RemoveScriptGrant(directory, id); err != nil {
				return err
			}
			if _, err := plugins.ClearScriptData(directory, id, false); err != nil {
				return err
			}
		}
		return pluginsRemovePackage(directory, kind, id, pathtrust.Join(kindDirectory, id))
	})
	if err != nil {
		return pluginsError(err)
	}
	return OK(nil)
}

// pluginsRemovePackage 根据不跟随链接的元数据分类，不能把不可读目录当成文件。
func pluginsRemovePackage(root *storage.Directory, kind, id, targetPath string) error {
	kindDirectory, err := root.OpenDirectory(kind)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if errors.Is(err, fs.ErrPermission) {
			// 和 Rust 的 symlink_metadata 一样：只有搜索权限时仍可确认叶子不存在。
			if _, statErr := os.Lstat(targetPath); errors.Is(statErr, fs.ErrNotExist) {
				return nil
			}
		}
		return err
	}
	defer kindDirectory.Close()
	info, err := kindDirectory.StatEntry(id)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Type.IsDir() {
		return kindDirectory.RemoveFile(id)
	}
	aside := fmt.Sprintf(".old-%s-%s", id, uuid.New().String())
	if err := storage.Rename(kindDirectory, id, kindDirectory, aside); err != nil {
		return err
	}
	return kindDirectory.RemoveTree(aside)
}
