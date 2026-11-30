package plugins

import (
	"errors"
	"slices"
	"time"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/base/text"
)

const ScriptGrantsFile = "script-grants.json"
const MaxScriptGrantsBytes = 256 * 1024
const MaxScriptGrantsEntries = 256
const MaxEnabledScripts = 8

type ScriptGrant struct {
	ID      string   `json:"id"`
	Hash    string   `json:"hash"`
	Enabled bool     `json:"enabled"`
	Granted []string `json:"granted"`
}

type ScriptGrantsDocument struct {
	RevisionEpoch uint64
	Revision      uint64
	Plugins       []ScriptGrant
}

func emptyScriptGrants() ScriptGrantsDocument {
	return ScriptGrantsDocument{Plugins: make([]ScriptGrant, 0)}
}

func loadScriptGrants(root *storage.Directory) (ScriptGrantsDocument, bool) {
	if root == nil {
		return emptyScriptGrants(), false
	}
	data, err := readInstalledFile(root, ScriptGrantsFile, MaxScriptGrantsBytes)
	if err != nil {
		return emptyScriptGrants(), false
	}
	return parseScriptGrants(data)
}

func parseScriptGrants(data []byte) (ScriptGrantsDocument, bool) {
	var version struct {
		_       serde.Serde `serde:"Version"`
		Version any         `serde:"format_version"`
	}
	if serde.Parse(data, &version) != nil {
		return emptyScriptGrants(), false
	}
	if version.Version != uint64(1) {
		return emptyScriptGrants(), true
	}
	var raw struct {
		_             serde.Serde `serde:"RawDocument"`
		RevisionEpoch uint64      `serde:"revision_epoch,default"`
		Revision      uint64      `serde:"revision,default"`
		Plugins       []any       `serde:"plugins,default"`
	}
	if serde.Parse(data, &raw) != nil || raw.Revision >= MaxScriptRevision || raw.RevisionEpoch >= MaxScriptRevision {
		return emptyScriptGrants(), false
	}
	document := emptyScriptGrants()
	document.Revision, document.RevisionEpoch = raw.Revision, raw.RevisionEpoch
	seen := map[string]bool{}
	for _, value := range raw.Plugins[:min(len(raw.Plugins), MaxScriptGrantsEntries)] {
		data, err := sjson.Marshal(value)
		if err != nil {
			continue
		}
		var entry struct {
			_       serde.Serde `serde:"RawEntry"`
			ID      string      `serde:"id"`
			Hash    string      `serde:"hash"`
			Enabled bool        `serde:"enabled,default"`
			Granted []string    `serde:"granted,default"`
		}
		if serde.Parse(data, &entry) != nil || !text.SafeID(entry.ID) || !scriptHashIsValid(entry.Hash) || seen[entry.ID] {
			continue
		}
		capabilities := make([]any, 0)
		for _, name := range scriptCapabilities {
			if slices.Contains(entry.Granted, name) {
				capabilities = append(capabilities, name)
			}
		}
		granted, err := parseScriptPermissions(map[string]any{"permissions": capabilities})
		if err != nil {
			continue
		}
		seen[entry.ID] = true
		document.Plugins = append(document.Plugins, ScriptGrant{ID: entry.ID, Hash: entry.Hash, Enabled: entry.Enabled, Granted: granted})
	}
	return document, false
}

func scriptHashIsValid(hash string) bool {
	if len(hash) != 64 {
		return false
	}
	for _, c := range hash {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// ReadScriptGrants 对缺失、损坏、不可读和未知格式的文档均返回空授权。
func ReadScriptGrants(root string) ScriptGrantsDocument {
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		return emptyScriptGrants()
	}
	defer directory.Close()
	document, _ := loadScriptGrants(directory)
	return document
}

func advanceScriptGrantRevision(document *ScriptGrantsDocument, now time.Time) {
	var ticks uint64
	if seconds := now.Unix(); seconds >= 0 {
		if uint64(seconds) > (MaxScriptRevision-1)/1_000_000 {
			ticks = MaxScriptRevision - 1
		} else {
			ticks = min(uint64(seconds)*1_000_000+uint64(now.Nanosecond())/1000, MaxScriptRevision-1)
		}
	}
	if document.Revision >= MaxScriptRevision-1 {
		document.RevisionEpoch++
		document.Revision = ticks
	} else {
		document.Revision = max(document.Revision+1, ticks)
	}
}

// ReorderScriptGrants 只调整顺序；调用方已持有根目录的 packs.lock 与进程锁。
func ReorderScriptGrants(root *storage.Directory, ids []string) (ScriptGrantsDocument, error) {
	document, unknown := loadScriptGrants(root)
	if unknown {
		return ScriptGrantsDocument{}, &Error{Code: "plugin_script_grants_format"}
	}
	remaining := append([]ScriptGrant(nil), document.Plugins...)
	ordered := make([]ScriptGrant, 0, len(remaining))
	seen := map[string]bool{}
	for _, id := range ids {
		position := slices.IndexFunc(remaining, func(grant ScriptGrant) bool { return grant.ID == id })
		if position < 0 {
			if seen[id] {
				return ScriptGrantsDocument{}, scriptGrantInvalid(id + " 重复了")
			}
			return ScriptGrantsDocument{}, scriptGrantInvalid("没有 " + id + " 的授权")
		}
		ordered = append(ordered, remaining[position])
		remaining = slices.Delete(remaining, position, position+1)
		seen[id] = true
	}
	document.Plugins = append(ordered, remaining...)
	advanceScriptGrantRevision(&document, time.Now())
	if err := writeScriptGrants(root, document); err != nil {
		return ScriptGrantsDocument{}, err
	}
	return document, nil
}

func writeScriptGrants(root *storage.Directory, document ScriptGrantsDocument) error {
	wire := struct {
		Version       uint64        `json:"format_version"`
		RevisionEpoch uint64        `json:"revision_epoch,omitzero"`
		Revision      uint64        `json:"revision"`
		Plugins       []ScriptGrant `json:"plugins"`
	}{1, document.RevisionEpoch, document.Revision, document.Plugins}
	data, err := sjson.MarshalPretty(wire)
	if err != nil {
		return err
	}
	if len(data) > MaxScriptGrantsBytes {
		return errors.New("script grants are too large")
	}
	return root.WriteFile(ScriptGrantsFile, data)
}
