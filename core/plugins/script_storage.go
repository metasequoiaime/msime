package plugins

import (
	"errors"
	"io/fs"
	"os"
	"slices"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/text"
)

// ScriptStorage 是运行时存储的文件一侧，不执行脚本或缓存授权。每次写入都在插件根锁内重读能力和代次。
type ScriptStorage struct{ root string }

func NewScriptStorage(root string) (*ScriptStorage, error) {
	if !pathtrust.IsAbs(root) {
		return nil, errors.New("script storage root must be absolute")
	}
	return &ScriptStorage{root: root}, nil
}

// Read 先读代次再读字节，避免把清除前的旧字节配上清除后的新代次；不可读、链接和超限内容均按空处理。
func (store *ScriptStorage) Read(id string) ([]byte, uint64, error) {
	if !text.SafeID(id) {
		return nil, 0, nil
	}
	root, err := storage.OpenPrivateDirectory(store.root)
	if err != nil {
		// 根目录只有搜索权限时，设置文档不可读，但仍可沿安全路径读已知的数据子目录。
		directory, openErr := storage.OpenPrivateDirectory(pathtrust.Join(store.root, ScriptDataDirectory))
		if openErr != nil {
			return nil, 0, nil
		}
		defer directory.Close()
		data, _ := readInstalledFile(directory, id+".bin", MaxScriptStorageBytes)
		return data, 0, nil
	}
	defer root.Close()
	settings, _ := loadScriptSettings(root)
	epoch := settings.Plugins[id].StorageEpoch
	directory, err := root.OpenDirectory(ScriptDataDirectory)
	if err != nil {
		return nil, epoch, nil
	}
	defer directory.Close()
	data, _ := readInstalledFile(directory, id+".bin", MaxScriptStorageBytes)
	return data, epoch, nil
}

// Write 返回是否接受整份缓冲。失去能力、代次过期、无根目录或超限时拒绝；真实 I/O 故障返回错误供 Engine 重试。
func (store *ScriptStorage) Write(id string, epoch uint64, data []byte) (bool, error) {
	if !text.SafeID(id) || len(data) > MaxScriptStorageBytes {
		return false, nil
	}
	if err := storage.RejectSymlink(store.root); err != nil {
		return false, err
	}
	if info, err := os.Lstat(store.root); err != nil || !info.IsDir() {
		return false, nil
	}
	write, err := LockRootWrite(store.root)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return store.refuseUnreadableRoot()
		}
		return false, err
	}
	defer write.Close()
	return writeScriptStorage(write.Directory, id, epoch, data)
}

// 只有搜索权限的根目录仍可能允许取得已有锁；原实现随后读不到授权，按拒绝丢弃缓冲，不能误作 I/O 故障无限重试。
func (store *ScriptStorage) refuseUnreadableRoot() (bool, error) {
	rootWrites.Lock()
	defer rootWrites.Unlock()
	file, err := storage.OpenPrivateLockFile(pathtrust.Join(store.root, PacksLockFile))
	if err != nil {
		return false, err
	}
	guard, err := filelock.Exclusive(file)
	if err != nil {
		return false, err
	}
	defer guard.Release()
	return false, nil
}

func writeScriptStorage(root *storage.Directory, id string, epoch uint64, data []byte) (bool, error) {
	grants, _ := loadScriptGrants(root)
	granted := slices.ContainsFunc(grants.Plugins, func(grant ScriptGrant) bool {
		return grant.ID == id && slices.Contains(grant.Granted, "persist_data")
	})
	settings, _ := loadScriptSettings(root)
	if !granted || settings.Plugins[id].StorageEpoch != epoch {
		return false, nil
	}
	if len(data) > 0 {
		if err := root.CreateDirectory(ScriptDataDirectory); err != nil && !errors.Is(err, fs.ErrExist) {
			return false, err
		}
	}
	directory, err := root.OpenDirectory(ScriptDataDirectory)
	if err != nil {
		if len(data) == 0 && errors.Is(err, fs.ErrNotExist) {
			return true, nil
		}
		return false, err
	}
	defer directory.Close()
	if len(data) == 0 {
		err = directory.RemoveFile(id + ".bin")
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	} else {
		err = directory.WriteFile(id+".bin", data)
	}
	return err == nil, err
}
