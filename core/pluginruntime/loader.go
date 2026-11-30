package pluginruntime

import (
	"encoding/json"
	"errors"
	"sync"

	"msime/core/base/pathtrust"
	"msime/core/plugins"
	msimeengine "msime/engine-go"
)

// Loader 在安全点读取授权和包，交给 Engine 的 owner 计划；不得复制，同一会话通过同一 Loader 串行重读，不在逐键路径读文件，也不持有根写锁调用 Engine。
type Loader struct {
	mu             sync.Mutex
	root, official string
	storage        *Storage
}

func NewLoader(root, official string) (*Loader, error) {
	if official != "" && !pathtrust.IsAbs(official) {
		return nil, errors.New("script runtime official root must be absolute")
	}
	store, err := NewStorage(root)
	if err != nil {
		return nil, err
	}
	return &Loader{root: root, official: official, storage: store}, nil
}

// Bind 每次重读而不缓存旧文件戳；调用方在聚焦前或显式重载的安全点调用，设置通知先记为待重载，保持下一次聚焦才更新实例的原规则。失败由 Engine 保留旧绑定供重试。
func (loader *Loader) Bind(session *msimeengine.InputSession) (plugins.ScriptRuntimeSnapshot, error) {
	loader.mu.Lock()
	defer loader.mu.Unlock()
	snapshot, err := plugins.LoadScriptRuntime(loader.root, loader.official)
	if err != nil {
		return snapshot, err
	}
	document, err := json.Marshal(snapshot.Document)
	if err != nil {
		return snapshot, err
	}
	err = session.SetScriptPlan(document, loader.storage)
	return snapshot, err
}
