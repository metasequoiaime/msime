package plugins

import (
	"os"
	"slices"

	"msime/core/base/boundedio"
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
)

const ScriptHealthFile = "script-health.json"
const MaxScriptHealthBytes = 64 * 1024

type ScriptHealth struct {
	ID       string `json:"id"`
	Hash     string `json:"hash"`
	Disabled string `json:"disabled"`
}

type ScriptGrantsView struct {
	Revision uint64                  `json:"revision"`
	Plugins  []ScriptGrant           `json:"plugins"`
	Health   []ScriptHealth          `json:"health"`
	Commands []ResolvedScriptCommand `json:"commands"`
}

// ScriptHealthRecords 沿用停用记录的字段容错，不把授权的 id 和哈希规则套到诊断文件上。
func ScriptHealthRecords(userData string) []ScriptHealth {
	empty := make([]ScriptHealth, 0)
	if !pathtrust.IsAbs(userData) {
		return empty
	}
	path := pathtrust.Join(userData, ScriptHealthFile)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxScriptHealthBytes {
		return empty
	}
	file, err := os.Open(path)
	if err != nil {
		return empty
	}
	defer file.Close()
	data, err := boundedio.ReadBounded(file, MaxScriptHealthBytes)
	if err != nil {
		return empty
	}
	var raw struct {
		_       serde.Serde `serde:"Document"`
		Version uint64      `serde:"format_version"`
		Plugins []any       `serde:"plugins,default"`
	}
	if serde.Parse(data, &raw) != nil || raw.Version != 1 {
		return empty
	}
	health := make([]ScriptHealth, 0)
	for _, value := range raw.Plugins {
		data, err := sjson.Marshal(value)
		if err != nil {
			continue
		}
		var entry struct {
			_        serde.Serde `serde:"Entry"`
			ID       string      `serde:"id"`
			Hash     string      `serde:"hash"`
			Disabled string      `serde:"disabled"`
		}
		if serde.Parse(data, &entry) == nil && slices.Contains([]string{"invalid", "init", "failed", "slow"}, entry.Disabled) {
			health = append(health, ScriptHealth{ID: entry.ID, Hash: entry.Hash, Disabled: entry.Disabled})
		}
	}
	return health
}

// ViewScriptGrants 只读声明，按原约定不在前台核对哈希或编译模块。
func ViewScriptGrants(root, official, userData string, document ScriptGrantsDocument, userTriggers []string) ScriptGrantsView {
	if document.Plugins == nil {
		document.Plugins = make([]ScriptGrant, 0)
	}
	commands := ResolveScriptCommands(userTriggers, grantedScriptCommands(root, official, document))
	return ScriptGrantsView{Revision: document.Revision, Plugins: document.Plugins, Health: ScriptHealthRecords(userData), Commands: commands}
}
