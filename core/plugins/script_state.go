package plugins

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/base/text"
)

const ScriptSettingsFile = "script-settings.json"
const MaxScriptSettingsBytes = 1024 * 1024
const MaxScriptSettingsEntries = 256
const MaxScriptRevision = 1 << 53

type ScriptPluginSettings struct {
	Values       map[string]any `json:"values"`
	StorageEpoch uint64         `json:"storage_epoch,omitzero"`
}

type ScriptSettingsDocument struct {
	Revision uint64
	Plugins  map[string]ScriptPluginSettings
}

type ScriptPluginStateView struct {
	ID           string         `json:"id"`
	Values       map[string]any `json:"values"`
	StorageBytes uint64         `json:"storage_bytes"`
}

func emptyScriptSettings() ScriptSettingsDocument {
	return ScriptSettingsDocument{Plugins: make(map[string]ScriptPluginSettings)}
}

// loadScriptSettings 的布尔值只表示未知格式；损坏、缺失或不可读文件按空文档处理。
func loadScriptSettings(root *storage.Directory) (ScriptSettingsDocument, bool) {
	if root == nil {
		return emptyScriptSettings(), false
	}
	data, err := readInstalledFile(root, ScriptSettingsFile, MaxScriptSettingsBytes)
	if err != nil {
		return emptyScriptSettings(), false
	}
	return parseScriptSettingsDocument(data)
}

func parseScriptSettingsDocument(data []byte) (ScriptSettingsDocument, bool) {
	var version struct {
		_       serde.Serde `serde:"Version"`
		Version any         `serde:"format_version"`
	}
	if serde.Parse(data, &version) != nil {
		return emptyScriptSettings(), false
	}
	if version.Version != uint64(1) {
		return emptyScriptSettings(), true
	}
	var raw struct {
		_        serde.Serde    `serde:"RawDocument"`
		Revision uint64         `serde:"revision,default"`
		Plugins  map[string]any `serde:"plugins,default"`
	}
	if serde.Parse(data, &raw) != nil {
		return emptyScriptSettings(), false
	}
	document := emptyScriptSettings()
	document.Revision = min(raw.Revision, MaxScriptRevision-1)
	ids := make([]string, 0, len(raw.Plugins))
	for id := range raw.Plugins {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if !text.SafeID(id) {
			continue
		}
		data, err := sjson.Marshal(raw.Plugins[id])
		if err != nil {
			continue
		}
		var entry struct {
			_            serde.Serde    `serde:"RawEntry"`
			Values       map[string]any `serde:"values,default"`
			StorageEpoch uint64         `serde:"storage_epoch,default"`
		}
		if serde.Parse(data, &entry) != nil {
			continue
		}
		if entry.Values == nil {
			entry.Values = make(map[string]any)
		}
		document.Plugins[id] = ScriptPluginSettings{Values: entry.Values, StorageEpoch: entry.StorageEpoch}
		if len(document.Plugins) == MaxScriptSettingsEntries {
			break
		}
	}
	return document, false
}

// writeScriptSettings 的调用方必须持有 plugins 根目录的 packs.lock 和进程锁。
func writeScriptSettings(root *storage.Directory, document ScriptSettingsDocument) error {
	wire := struct {
		Version  uint64                          `json:"format_version"`
		Revision uint64                          `json:"revision"`
		Plugins  map[string]ScriptPluginSettings `json:"plugins"`
	}{1, document.Revision, document.Plugins}
	data, err := sjson.MarshalPretty(wire)
	if err != nil {
		return err
	}
	if len(data) > MaxScriptSettingsBytes {
		return errors.New("script settings are too large")
	}
	return root.WriteFile(ScriptSettingsFile, data)
}

func scriptGrantInvalid(detail string) error {
	return &Error{Code: "plugin_script_grant_invalid", Detail: detail}
}

func scriptMissing(err error) error {
	var failure *Error
	if errors.As(err, &failure) {
		return &Error{Code: "plugin_script_missing", Detail: failure.Detail}
	}
	return &Error{Code: "plugin_script_missing", Detail: err.Error()}
}

func scriptDeclarationRoot(root, official, id string) (string, error) {
	if !text.SafeID(id) {
		return "", scriptGrantInvalid("插件 id 无效")
	}
	if IsOfficial(Script, id) {
		if official == "" {
			return "", &Error{Code: "plugin_script_missing", Detail: "内置插件包不可用"}
		}
		return official, nil
	}
	return root, nil
}

func scriptView(id string, pack *Package, document ScriptSettingsDocument, size uint64) ScriptPluginStateView {
	values := make(map[string]any)
	settings, _ := pack.Summary["settings"].([]ScriptSetting)
	stored := document.Plugins[id].Values
	for _, setting := range settings {
		key := setting["key"].(string)
		values[key] = setting.Value(stored[key])
	}
	return ScriptPluginStateView{ID: id, Values: values, StorageBytes: size}
}

// ScriptPluginState 只读声明和元数据，不编译模块，也不创建根目录或写锁。
func ScriptPluginState(root, official, id string) (ScriptPluginStateView, error) {
	selected, err := scriptDeclarationRoot(root, official, id)
	if err != nil {
		return ScriptPluginStateView{}, err
	}
	pack, err := readInstalledForEditor(selected, Script, id)
	if err != nil {
		return ScriptPluginStateView{}, scriptMissing(err)
	}
	directory, _ := storage.OpenPrivateDirectory(root)
	if directory != nil {
		defer directory.Close()
	}
	document, _ := loadScriptSettings(directory)
	// 只读状态沿用 Rust 的元数据查询，父目录只有搜索权限时仍可报告大小。
	return scriptView(id, pack, document, scriptStorageSize(root, id)), nil
}

// UpdateScriptSettings 整份替换一个插件的值；调用方已持有 packs.lock 和进程锁。
func UpdateScriptSettings(root *storage.Directory, official, id string, values map[string]any) (ScriptPluginStateView, error) {
	selected, err := scriptDeclarationRoot("", official, id)
	if err != nil {
		return ScriptPluginStateView{}, err
	}
	var pack *Package
	if selected != "" {
		pack, err = readInstalledForEditor(selected, Script, id)
	} else {
		var parent *storage.Directory
		info, statErr := root.StatEntry(string(Script))
		if statErr == nil && info.Type&fs.ModeSymlink != 0 {
			err = invalid("插件所在目录是符号链接")
		} else if parent, err = root.OpenDirectory(string(Script)); err != nil {
			err = invalid("插件文件夹不存在")
		} else {
			defer parent.Close()
			pack, err = readInstalledUnread(parent, Script, id)
		}
	}
	if err != nil {
		return ScriptPluginStateView{}, scriptMissing(err)
	}
	settings, _ := pack.Summary["settings"].([]ScriptSetting)
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		var declared ScriptSetting
		for _, setting := range settings {
			if setting["key"] == key {
				declared = setting
				break
			}
		}
		if declared == nil {
			return ScriptPluginStateView{}, &Error{Code: "plugin_script_setting_invalid", Detail: "清单里没有设置项 " + key}
		}
		if !declared.Accepts(values[key]) {
			return ScriptPluginStateView{}, &Error{Code: "plugin_script_setting_invalid", Detail: fmt.Sprintf("设置项 %s 的值不合规", key)}
		}
	}
	document, unknown := loadScriptSettings(root)
	if unknown {
		return ScriptPluginStateView{}, &Error{Code: "plugin_script_settings_format"}
	}
	entry, exists := document.Plugins[id]
	if !exists && len(document.Plugins) >= MaxScriptSettingsEntries {
		return ScriptPluginStateView{}, &Error{Code: "plugin_script_setting_invalid", Detail: "设置过的脚本插件太多"}
	}
	if values == nil {
		values = make(map[string]any)
	}
	entry.Values = values
	document.Plugins[id] = entry
	document.Revision = min(document.Revision+1, MaxScriptRevision-1)
	if err := writeScriptSettings(root, document); err != nil {
		return ScriptPluginStateView{}, err
	}
	return scriptView(id, pack, document, scriptStorageSize(root.Name(), id)), nil
}
