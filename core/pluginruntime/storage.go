// Package pluginruntime 把 Go 的插件文件事务接到 Engine 的运行时回调，不把原生加载器引入管理服务。
package pluginruntime

import (
	"msime/core/plugins"
	msimeengine "msime/engine-go"
)

// Storage 可直接传给 InputSession.SetScripts；能力和代次校验由 Go 文件事务持有。
type Storage struct{ source *plugins.ScriptStorage }

var _ msimeengine.ScriptStorage = (*Storage)(nil)

func NewStorage(root string) (*Storage, error) {
	source, err := plugins.NewScriptStorage(root)
	if err != nil {
		return nil, err
	}
	return &Storage{source: source}, nil
}

func (store *Storage) Read(id string) ([]byte, uint64, error) { return store.source.Read(id) }

func (store *Storage) Write(id string, epoch uint64, data []byte) (msimeengine.StorageWriteResult, error) {
	saved, err := store.source.Write(id, epoch, data)
	if err != nil {
		return msimeengine.StorageSaved, err
	}
	if !saved {
		return msimeengine.StorageRefused, nil
	}
	return msimeengine.StorageSaved, nil
}
