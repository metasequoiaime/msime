package svc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"msime/core/base/sjson"
	"msime/core/plugins"
)

const syntheticScriptSettings = `
[[script.settings]]
key='flag'
title='开关'
type='bool'
default=true
[[script.settings]]
key='choice'
title='选项'
type='choice'
options=[{value='a',title='甲'},{value='b',title='乙'}]
default='a'
[[script.settings]]
key='number'
title='数量'
type='number'
min=-5
max=10
default=3
[[script.settings]]
key='text'
title='文本'
type='text'
max_length=4
default='合成'
`

func scriptSettingsFixture(t *testing.T, state, id string) string {
	t.Helper()
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	root := filepath.Join(state, "plugins")
	directory := filepath.Join(root, "script", id)
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := strings.Replace(syntheticScriptManifest, "id='synthetic'", fmt.Sprintf("id='%s'", id), 1) + syntheticScriptSettings
	writeScriptTestFile(t, filepath.Join(directory, "plugin.toml"), []byte(manifest))
	// 设置读写不得编译或执行这个无效模块。
	writeScriptTestFile(t, filepath.Join(directory, "main.wasm"), []byte{1})
	return root
}

func writeScriptTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func scriptSettingsRequest(t *testing.T, state, operation, id string, values any) []byte {
	t.Helper()
	action := map[string]any{"operation": operation, "id": id}
	if operation == "set_script_settings" {
		action["values"] = values
	}
	rust := &pluginsRemoveRustRecorder{}
	raw := pluginCatalogCall(t, map[string]any{"state_root": state, "action": action}, rust)
	if rust.called {
		t.Fatalf("%s called Rust: %s", operation, raw)
	}
	return raw
}

func readScriptTestDocument(t *testing.T, root string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, plugins.ScriptSettingsFile))
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := sjson.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	return document
}

func TestPluginsScriptSettingsReplacePreservesEpochAndGrants(t *testing.T) {
	state := t.TempDir()
	root := scriptSettingsFixture(t, state, "synthetic")
	grants := []byte(`{"format_version":1,"revision":7,"plugins":[]}`)
	writeScriptTestFile(t, filepath.Join(root, "script-grants.json"), grants)
	writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), []byte(`{"format_version":1,"revision":4,"plugins":{"synthetic":{"values":{"removed":"old"},"storage_epoch":8},"other":{"values":{"untouched":true}}}}`))
	writeScriptTestFile(t, filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin"), []byte("synthetic-data"))
	raw := scriptSettingsRequest(t, state, "set_script_settings", "synthetic", json.RawMessage(`{"number":-5,"text":"😀ab","flag":false,"choice":"b"}`))
	if !bytes.Contains(raw, []byte(`"ok":true`)) || !bytes.Contains(raw, []byte(`"storage_bytes":14`)) || !bytes.Contains(raw, []byte(`"number":-5`)) {
		t.Fatalf("set: %s", raw)
	}
	document := readScriptTestDocument(t, root)
	entries := document["plugins"].(map[string]any)
	entry := entries["synthetic"].(map[string]any)
	if document["revision"] != uint64(5) || entry["storage_epoch"] != uint64(8) || len(entry["values"].(map[string]any)) != 4 || entries["other"] == nil {
		t.Fatalf("lost document state: %#v", document)
	}
	raw = scriptSettingsRequest(t, state, "set_script_settings", "synthetic", map[string]any{})
	if !bytes.Contains(raw, []byte(`"number":3`)) || !bytes.Contains(raw, []byte(`"flag":true`)) {
		t.Fatalf("omitted fields did not revert to defaults: %s", raw)
	}
	data, err := os.ReadFile(filepath.Join(root, "script-grants.json"))
	if err != nil || !bytes.Equal(data, grants) {
		t.Fatalf("settings changed grants: %v %s", err, data)
	}
	if len(readScriptTestDocument(t, root)["plugins"].(map[string]any)["synthetic"].(map[string]any)["values"].(map[string]any)) != 0 {
		t.Fatal("settings were merged instead of replaced")
	}
}

func TestPluginsScriptSettingsReadAndInvalidIDDoNotCreateRoot(t *testing.T) {
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	for _, operation := range []string{"script_plugin_state", "set_script_settings", "clear_script_data"} {
		state := t.TempDir()
		raw := scriptSettingsRequest(t, state, operation, "../outside", map[string]any{})
		if !bytes.Contains(raw, []byte(`"error":"plugin_script_grant_invalid"`)) {
			t.Fatalf("invalid id: %s", raw)
		}
		if operation != "set_script_settings" {
			raw = scriptSettingsRequest(t, state, operation, "missing", nil)
			if !bytes.Contains(raw, []byte(`"error":"plugin_script_missing"`)) {
				t.Fatalf("missing plugin: %s", raw)
			}
		}
		if entries, err := os.ReadDir(state); err != nil || len(entries) != 0 {
			t.Fatal("read or invalid id created storage")
		}
	}
}

func TestPluginsScriptSettingsRetainsUnresolvedParentChecks(t *testing.T) {
	state := t.TempDir()
	root := scriptSettingsFixture(t, state, "synthetic")
	for _, operation := range []string{"script_plugin_state", "clear_script_data"} {
		raw := scriptSettingsRequest(t, state+"/missing/..", operation, "synthetic", nil)
		if !bytes.Contains(raw, []byte(`"error":"plugin_script_missing"`)) {
			t.Fatalf("missing ancestor was cleaned: %s", raw)
		}
		if _, err := os.Stat(filepath.Join(state, "missing")); !os.IsNotExist(err) {
			t.Fatal("read or clear created the missing ancestor")
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(state, "linked")); err != nil {
		t.Fatal(err)
	}
	for _, operation := range []string{"set_script_settings", "clear_script_data"} {
		raw := scriptSettingsRequest(t, state+"/linked/..", operation, "synthetic", map[string]any{})
		if !bytes.Contains(raw, []byte(`"error":"plugin_storage"`)) {
			t.Fatalf("symlink ancestor was cleaned: %s", raw)
		}
	}
	if _, err := os.Stat(filepath.Join(root, plugins.ScriptSettingsFile)); !os.IsNotExist(err) {
		t.Fatal("rejected path still wrote settings")
	}
}

func TestPluginsScriptSettingsRejectsWholeUpdateWithoutChanges(t *testing.T) {
	state := t.TempDir()
	root := scriptSettingsFixture(t, state, "synthetic")
	before := []byte(`{"format_version":1,"revision":4,"plugins":{"synthetic":{"values":{"number":5},"storage_epoch":2}}}`)
	writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), before)
	for _, values := range []string{`{"unknown":1}`, `{"number":3.0}`, `{"number":11}`, `{"number":1,"flag":1}`, `{"text":"😀abc"}`, `{"text":"a\u200b"}`, `{"choice":"unknown"}`} {
		raw := scriptSettingsRequest(t, state, "set_script_settings", "synthetic", json.RawMessage(values))
		if !bytes.Contains(raw, []byte(`"error":"plugin_script_setting_invalid"`)) {
			t.Fatalf("%s: %s", values, raw)
		}
		data, err := os.ReadFile(filepath.Join(root, plugins.ScriptSettingsFile))
		if err != nil || !bytes.Equal(data, before) {
			t.Fatalf("invalid update changed file: %v", err)
		}
	}
	for _, action := range []map[string]any{
		{"operation": "set_script_settings", "id": "synthetic"},
		{"operation": "set_script_settings", "id": "synthetic", "values": nil},
		{"operation": "script_plugin_state", "id": "synthetic", "extra": true},
	} {
		rust := &pluginsRemoveRustRecorder{}
		raw := pluginCatalogCall(t, map[string]any{"state_root": state, "action": action}, rust)
		if rust.called || !bytes.Contains(raw, []byte(`"error":"invalid"`)) {
			t.Fatalf("invalid request: %s", raw)
		}
	}
}

func TestPluginsScriptSettingsClearAndUnknownFormat(t *testing.T) {
	state := t.TempDir()
	root := scriptSettingsFixture(t, state, "synthetic")
	writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), []byte(`{"format_version":1,"revision":9007199254740991,"plugins":{"synthetic":{"values":{"number":7},"storage_epoch":18446744073709551615}}}`))
	file := filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin")
	writeScriptTestFile(t, file, []byte("synthetic-data"))
	raw := scriptSettingsRequest(t, state, "clear_script_data", "synthetic", nil)
	if !bytes.Contains(raw, []byte(`"ok":true`)) || !bytes.Contains(raw, []byte(`"number":7`)) || !bytes.Contains(raw, []byte(`"storage_bytes":0`)) {
		t.Fatalf("clear: %s", raw)
	}
	document := readScriptTestDocument(t, root)
	if document["revision"] != uint64(plugins.MaxScriptRevision-1) || document["plugins"].(map[string]any)["synthetic"].(map[string]any)["storage_epoch"] != ^uint64(0) {
		t.Fatalf("revision or epoch overflowed: %#v", document)
	}
	if _, err := os.Lstat(file); !os.IsNotExist(err) {
		t.Fatal("data file was not removed")
	}
	unknown := []byte(`{"format_version":2,"plugins":{"synthetic":{"values":{"number":8}}}}`)
	writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), unknown)
	writeScriptTestFile(t, file, []byte("synthetic-data"))
	raw = scriptSettingsRequest(t, state, "set_script_settings", "synthetic", map[string]any{})
	if !bytes.Contains(raw, []byte(`"error":"plugin_script_settings_format"`)) {
		t.Fatalf("unknown format overwritten: %s", raw)
	}
	raw = scriptSettingsRequest(t, state, "clear_script_data", "synthetic", nil)
	if !bytes.Contains(raw, []byte(`"ok":true`)) || !bytes.Contains(raw, []byte(`"number":3`)) {
		t.Fatalf("clear unknown format: %s", raw)
	}
	data, err := os.ReadFile(filepath.Join(root, plugins.ScriptSettingsFile))
	if err != nil || !bytes.Equal(data, unknown) {
		t.Fatalf("clear changed unknown format: %v", err)
	}
}

func TestPluginsScriptSettingsConcurrentTransactions(t *testing.T) {
	state := t.TempDir()
	for i := 0; i < 12; i++ {
		scriptSettingsFixture(t, state, fmt.Sprintf("synthetic-%02d", i))
	}
	var workers sync.WaitGroup
	for i := 0; i < 12; i++ {
		workers.Go(func() {
			raw := scriptSettingsRequest(t, state, "set_script_settings", fmt.Sprintf("synthetic-%02d", i), map[string]any{"number": int64(i % 10)})
			if !bytes.Contains(raw, []byte(`"ok":true`)) {
				t.Errorf("transaction failed: %s", raw)
			}
		})
	}
	workers.Wait()
	document := readScriptTestDocument(t, filepath.Join(state, "plugins"))
	if document["revision"] != uint64(12) || len(document["plugins"].(map[string]any)) != 12 {
		t.Fatalf("concurrent writes lost updates: %#v", document)
	}
}

func TestPluginsScriptSettingsSymlinkIsolation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("符号链接用例在 Unix 上运行")
	}
	state := t.TempDir()
	root := scriptSettingsFixture(t, state, "synthetic")
	outside := filepath.Join(t.TempDir(), "outside.bin")
	data := []byte("synthetic-private")
	writeScriptTestFile(t, outside, data)
	storage := filepath.Join(root, plugins.ScriptDataDirectory)
	if err := os.Mkdir(storage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(storage, "synthetic.bin")); err != nil {
		t.Fatal(err)
	}
	raw := scriptSettingsRequest(t, state, "clear_script_data", "synthetic", nil)
	if !bytes.Contains(raw, []byte(`"ok":true`)) {
		t.Fatalf("clear linked leaf: %s", raw)
	}
	if err := os.Remove(storage); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outside), storage); err != nil {
		t.Fatal(err)
	}
	raw = scriptSettingsRequest(t, state, "clear_script_data", "synthetic", nil)
	if !bytes.Contains(raw, []byte(`"error":"storage"`)) {
		t.Fatalf("linked data directory accepted: %s", raw)
	}
	stored, err := os.ReadFile(outside)
	if err != nil || !bytes.Equal(stored, data) {
		t.Fatal("clear followed external link")
	}
}
