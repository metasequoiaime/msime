package plugins

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

// ScriptModuleValidator 只校验模块，不执行代码；模块问题与 Engine 调用失败分别返回。
type ScriptModuleValidator interface {
	ValidateScriptModule(module []byte, permissions, hooks []string, memoryPages uint32) (detail string, err error)
}

// ScriptGrantCapabilities 在建目录之前拒绝未知名字；重复项去重，规则检查留在模块校验之后。
func ScriptGrantCapabilities(names []string) ([]string, error) {
	for _, name := range names {
		if !slices.Contains(scriptCapabilities, name) {
			return nil, scriptGrantInvalid("未知的能力 " + name)
		}
	}
	ordered := make([]string, 0, len(scriptCapabilities))
	for _, name := range scriptCapabilities {
		if slices.Contains(names, name) {
			ordered = append(ordered, name)
		}
	}
	return ordered, nil
}

// SetScriptGrant 的调用方已校验 id、规范化能力并持有根目录的两把写锁。哈希、模块、权限与资源准入均通过后才写授权。
func SetScriptGrant(root *storage.Directory, official, id, hash string, enabled bool, granted []string, validator ScriptModuleValidator) (ScriptGrantsDocument, error) {
	installed, err := loadScriptForGrant(root, official, id)
	if err != nil {
		return ScriptGrantsDocument{}, scriptMissing(err)
	}
	if installed.Summary["content_hash"] != hash {
		return ScriptGrantsDocument{}, &Error{Code: "plugin_script_changed"}
	}
	moduleName := installed.Summary["module"].(string)
	permissions := installed.Summary["permissions"].([]string)
	hooks := installed.Summary["hooks"].([]string)
	pages := installed.Summary["memory_pages"].(uint32)
	detail, err := validator.ValidateScriptModule(installed.Files[moduleName], permissions, hooks, pages)
	if err != nil {
		return ScriptGrantsDocument{}, &Error{Code: "engine_error"}
	}
	if detail != "" {
		return ScriptGrantsDocument{}, scriptGrantInvalid(moduleName + " 不是有效的脚本模块：" + detail)
	}
	for _, name := range granted {
		if !slices.Contains(permissions, name) {
			return ScriptGrantsDocument{}, scriptGrantInvalid("清单没有申请 " + name)
		}
	}
	items := make([]any, len(granted))
	for i, name := range granted {
		items[i] = name
	}
	if _, err := parseScriptPermissions(map[string]any{"permissions": items}); err != nil {
		var failure *Error
		if errors.As(err, &failure) {
			return ScriptGrantsDocument{}, scriptGrantInvalid(failure.Detail)
		}
		return ScriptGrantsDocument{}, err
	}
	document, unknown := loadScriptGrants(root)
	if unknown {
		return ScriptGrantsDocument{}, &Error{Code: "plugin_script_grants_format"}
	}
	document.Plugins = slices.DeleteFunc(document.Plugins, func(grant ScriptGrant) bool {
		if IsOfficial(Script, grant.ID) {
			if official == "" {
				return false
			}
			_, err := os.Lstat(pathtrust.Join(pathtrust.Join(official, string(Script)), grant.ID))
			return errors.Is(err, fs.ErrNotExist)
		}
		return scriptEntryMissing(root, string(Script), grant.ID)
	})
	if enabled {
		if err := admitScriptGrant(root, official, document, installed); err != nil {
			return ScriptGrantsDocument{}, err
		}
	}
	position := slices.IndexFunc(document.Plugins, func(grant ScriptGrant) bool { return grant.ID == id })
	hadStorage := position >= 0 && slices.Contains(document.Plugins[position].Granted, "persist_data")
	if scriptStorageEntryExists(root, id) {
		hadStorage = true
	}
	if !slices.Contains(granted, "persist_data") && hadStorage {
		if _, err := ClearScriptData(root, id, true); err != nil {
			return ScriptGrantsDocument{}, err
		}
	}
	entry := ScriptGrant{ID: id, Hash: hash, Enabled: enabled, Granted: granted}
	if position >= 0 {
		document.Plugins[position] = entry
	} else {
		if len(document.Plugins) >= MaxScriptGrantsEntries {
			return ScriptGrantsDocument{}, scriptGrantInvalid("授权的脚本插件太多")
		}
		document.Plugins = append(document.Plugins, entry)
	}
	advanceScriptGrantRevision(&document, time.Now())
	if err := writeScriptGrants(root, document); err != nil {
		return ScriptGrantsDocument{}, err
	}
	return document, nil
}

func scriptEntryMissing(root *storage.Directory, parentName, id string) bool {
	parent, err := root.OpenDirectory(parentName)
	if err == nil {
		defer parent.Close()
		_, err = parent.StatEntry(id)
		return errors.Is(err, fs.ErrNotExist)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	// 只读元数据沿用原搜索权限和父链接语义，写入仍只通过已打开的根目录。
	_, err = os.Lstat(pathtrust.Join(pathtrust.Join(root.Name(), parentName), id))
	return errors.Is(err, fs.ErrNotExist)
}

func scriptStorageEntryExists(root *storage.Directory, id string) bool {
	parent, err := root.OpenDirectory(ScriptDataDirectory)
	if err == nil {
		defer parent.Close()
		_, err = parent.StatEntry(id + ".bin")
		return err == nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	_, err = os.Lstat(pathtrust.Join(pathtrust.Join(root.Name(), ScriptDataDirectory), id+".bin"))
	return err == nil
}

func admitScriptGrant(root *storage.Directory, official string, document ScriptGrantsDocument, installed *Package) error {
	var others []ScriptGrant
	count := 0
	for _, grant := range document.Plugins {
		if !grant.Enabled {
			continue
		}
		if count == MaxEnabledScripts {
			break
		}
		count++
		if grant.ID != installed.ID {
			others = append(others, grant)
		}
	}
	if len(others) >= MaxEnabledScripts {
		return &Error{Code: "plugin_script_limit"}
	}
	total := scriptGrantMemory(installed)
	for _, grant := range others {
		pack, err := loadScriptForGrant(root, official, grant.ID)
		if err == nil && pack.Summary["content_hash"] == grant.Hash {
			total += scriptGrantMemory(pack)
		}
	}
	if total > 64*1024*1024 {
		return &Error{Code: "plugin_script_memory"}
	}
	return nil
}

// scriptGrantMemory 和运行时的准入总账相同：模块翻译上界、固定开销、栈、声明内存、自带数据和声明的存储缓冲。
func scriptGrantMemory(pack *Package) uint64 {
	module := pack.Summary["module"].(string)
	bytes := uint64(len(pack.Files[module]))*128 + 256*1024 + 65536
	bytes += uint64(pack.Summary["memory_pages"].(uint32)) * 65536
	data, _ := pack.Summary["data"].([]string)
	for _, name := range data {
		bytes += uint64(len(pack.Files[name]))
	}
	if slices.Contains(pack.Summary["permissions"].([]string), "persist_data") {
		bytes += MaxScriptStorageBytes
	}
	return bytes
}
