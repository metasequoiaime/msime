package plugins

import (
	"errors"
	"slices"
	"strconv"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

// ScriptBytes 只把二进制字节编码成 Engine 需要的 JSON 整数数组，不使用 []byte 的 Base64 编码。
type ScriptBytes []byte

func (data ScriptBytes) MarshalJSON() ([]byte, error) {
	encoded := make([]byte, 0, 2+len(data)*4)
	encoded = append(encoded, '[')
	for i, value := range data {
		if i != 0 {
			encoded = append(encoded, ',')
		}
		encoded = strconv.AppendUint(encoded, uint64(value), 10)
	}
	return append(encoded, ']'), nil
}

type ScriptRuntimeDeclaration struct {
	Permissions []string `json:"permissions"`
	Hooks       []string `json:"hooks"`
	MemoryPages uint32   `json:"memory_pages"`
}

type ScriptRuntimeCommand struct {
	Trigger  string `json:"trigger"`
	Title    string `json:"title"`
	Extended bool   `json:"extended,omitempty"`
}

type ScriptRuntimePack struct {
	ID          string                   `json:"id"`
	Hash        string                   `json:"hash"`
	Module      ScriptBytes              `json:"module"`
	Declaration ScriptRuntimeDeclaration `json:"declaration"`
	Granted     []string                 `json:"granted"`
	Commands    []ScriptRuntimeCommand   `json:"commands,omitempty"`
	Settings    []string                 `json:"settings,omitempty"`
	Data        []ScriptBytes            `json:"data,omitempty"`
	Pending     bool                     `json:"pending,omitempty"`
}

type ScriptRuntimeDocument struct {
	Packs          []ScriptRuntimePack   `json:"packs"`
	GrantsRevision ScriptRuntimeRevision `json:"grants_revision"`
}

type ScriptRuntimeRevision struct {
	Epoch uint64 `json:"epoch"`
	Value uint64 `json:"value"`
}

// ScriptRuntimeIssue 描述等待重新加载的包，不写入 Engine 的编译或熔断诊断。
type ScriptRuntimeIssue struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
	Detail string `json:"detail,omitempty"`
}

type ScriptRuntimeSnapshot struct {
	Document         ScriptRuntimeDocument `json:"document"`
	RevisionEpoch    uint64                `json:"revision_epoch"`
	Revision         uint64                `json:"revision"`
	SettingsRevision uint64                `json:"settings_revision"`
	Issues           []ScriptRuntimeIssue  `json:"issues"`
}

// LoadScriptRuntime 只读前八个启用授权及各自同一份包快照，不创建目录或写锁。缺失和哈希不符的包保留等待位置，不把后面的授权提前补入。
func LoadScriptRuntime(root, official string) (ScriptRuntimeSnapshot, error) {
	snapshot := ScriptRuntimeSnapshot{Document: ScriptRuntimeDocument{Packs: make([]ScriptRuntimePack, 0)}, Issues: make([]ScriptRuntimeIssue, 0)}
	if !pathtrust.IsAbs(root) || official != "" && !pathtrust.IsAbs(official) {
		return snapshot, errors.New("script runtime roots must be absolute")
	}
	if !Script.Supported() {
		return snapshot, nil
	}
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		return snapshot, nil
	}
	defer directory.Close()
	grants, _ := loadScriptGrants(directory)
	settings, _ := loadScriptSettings(directory)
	snapshot.RevisionEpoch, snapshot.Revision, snapshot.SettingsRevision = grants.RevisionEpoch, grants.Revision, settings.Revision
	snapshot.Document.GrantsRevision = ScriptRuntimeRevision{Epoch: grants.RevisionEpoch, Value: grants.Revision}
	for _, grant := range grants.Plugins {
		if !grant.Enabled {
			continue
		}
		if len(snapshot.Document.Packs) == MaxEnabledScripts {
			break
		}
		entry := ScriptRuntimePack{ID: grant.ID, Hash: grant.Hash, Granted: grant.Granted, Pending: true, Declaration: ScriptRuntimeDeclaration{Permissions: []string{}, Hooks: []string{}, MemoryPages: DefaultScriptMemoryPages}}
		pack, loadErr := loadScriptForGrant(directory, official, grant.ID)
		if loadErr == nil && pack.Summary["content_hash"] == grant.Hash {
			entry.Pending = false
			entry.Module = ScriptBytes(pack.Files[pack.Summary["module"].(string)])
			names, _ := pack.Summary["data"].([]string)
			for _, name := range names {
				entry.Data = append(entry.Data, ScriptBytes(pack.Files[name]))
			}
		} else {
			issue := ScriptRuntimeIssue{ID: grant.ID, Reason: "changed"}
			if loadErr != nil {
				issue.Reason = "missing"
				var failure *Error
				if errors.As(loadErr, &failure) {
					issue.Detail = failure.Detail
				}
			}
			snapshot.Issues = append(snapshot.Issues, issue)
			// 等待项仍按当前声明提供指令与设置，和原运行时的只读前台计划一致。
			selected := root
			if IsOfficial(Script, grant.ID) {
				selected = official
			}
			pack = nil
			if selected != "" {
				pack, _ = readInstalledForEditor(selected, Script, grant.ID)
			}
		}
		if pack != nil {
			entry.Declaration = ScriptRuntimeDeclaration{Permissions: pack.Summary["permissions"].([]string), Hooks: pack.Summary["hooks"].([]string), MemoryPages: pack.Summary["memory_pages"].(uint32)}
			declaredSettings, _ := pack.Summary["settings"].([]ScriptSetting)
			entry.Settings = ScriptSettingValues(declaredSettings, settings.Plugins[grant.ID].Values)
			if slices.Contains(entry.Granted, "provide_commands") && slices.Contains(entry.Declaration.Permissions, "provide_commands") {
				commands, _ := pack.Summary["commands"].([]map[string]any)
				for _, command := range commands {
					entry.Commands = append(entry.Commands, ScriptRuntimeCommand{Trigger: command["trigger"].(string), Title: command["title"].(string), Extended: command["arguments"] == "extended"})
				}
			}
		}
		snapshot.Document.Packs = append(snapshot.Document.Packs, entry)
	}
	return snapshot, nil
}
