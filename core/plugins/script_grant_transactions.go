package plugins

import (
	"slices"
	"time"

	"msime/core/base/storage"
)

// InstallScriptGrant 在整包替换前收紧旧授权；只有原包目录仍在且内容哈希相同才保留能力。调用方已持有两把根目录写锁，不改设置和存储。
func InstallScriptGrant(root *storage.Directory, id, hash string, replacesInstalled bool) error {
	document, unknown := loadScriptGrants(root)
	if unknown {
		return nil
	}
	position := slices.IndexFunc(document.Plugins, func(grant ScriptGrant) bool { return grant.ID == id })
	if position < 0 {
		return nil
	}
	entry := &document.Plugins[position]
	if !replacesInstalled || entry.Hash != hash {
		entry.Enabled = false
		entry.Granted = []string{}
	}
	advanceScriptGrantRevision(&document, time.Now())
	return writeScriptGrants(root, document)
}

// RemoveScriptGrant 在移走包之前收回授权；调用方已持有 packs.lock 与进程锁。缺失、损坏、未知格式或没有对应条目的文档保持原样。
func RemoveScriptGrant(root *storage.Directory, id string) error {
	document, unknown := loadScriptGrants(root)
	if unknown {
		return nil
	}
	position := slices.IndexFunc(document.Plugins, func(grant ScriptGrant) bool { return grant.ID == id })
	if position < 0 {
		return nil
	}
	document.Plugins = slices.Delete(document.Plugins, position, position+1)
	advanceScriptGrantRevision(&document, time.Now())
	return writeScriptGrants(root, document)
}
