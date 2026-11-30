//go:build bridge

package svc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"msime/core/plugins"
)

func TestPluginsScriptSettingsMatchesRustHostAPI(t *testing.T) {
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	type fileState struct {
		exists bool
		data   []byte
	}
	read := func(path string) fileState {
		t.Helper()
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			return fileState{}
		}
		if err != nil {
			t.Fatal(err)
		}
		return fileState{true, data}
	}
	type comparison struct {
		name     string
		root     string
		response any
		settings fileState
		storage  fileState
	}
	var cases []comparison
	var requests []map[string]any
	add := func(name, operation, id, document string, values any, prepare func(string, string)) {
		t.Helper()
		states := []string{t.TempDir(), t.TempDir()}
		for _, state := range states {
			root := scriptSettingsFixture(t, state, "synthetic")
			if document != "" {
				writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), []byte(document))
			}
			writeScriptTestFile(t, filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin"), []byte("synthetic-storage"))
			if prepare != nil {
				prepare(state, root)
			}
		}
		action := map[string]any{"operation": operation, "id": id}
		if operation == "set_script_settings" {
			action["values"] = values
		}
		rust := &pluginsRemoveRustRecorder{}
		raw := pluginCatalogCall(t, map[string]any{"state_root": states[0], "action": action}, rust)
		var response any
		if rust.called || json.Unmarshal(raw, &response) != nil {
			t.Fatalf("%s: unexpected response %s", name, raw)
		}
		goRoot := filepath.Join(states[0], "plugins")
		cases = append(cases, comparison{name: name, root: filepath.Join(states[1], "plugins"), response: response, settings: read(filepath.Join(goRoot, plugins.ScriptSettingsFile)), storage: read(filepath.Join(goRoot, plugins.ScriptDataDirectory, "synthetic.bin"))})
		requests = append(requests, map[string]any{"state_root": states[1], "action": action})
	}
	documents := []string{
		"", "broken", `{}`, `{"format_version":2}`, `{"format_version":null}`, `{"format_version":1.0}`, `{"format_version":"1"}`,
		`{"format_version":1}`, `{"format_version":1,"revision":null}`, `{"format_version":1,"revision":-1}`, `{"format_version":1,"revision":2.0}`, `{"format_version":1,"plugins":null}`, `{"format_version":1,"plugins":[]}`,
		`{"format_version":1,"revision":4,"plugins":{"synthetic":{"values":{"number":5,"flag":false,"choice":"b","text":"😀ab"},"storage_epoch":2},"other":{"values":{"text":"保留"},"storage_epoch":1}}}`,
		`{"format_version":1,"revision":18446744073709551615,"plugins":{"synthetic":{"values":{"number":8},"storage_epoch":18446744073709551615}}}`,
		`{"format_version":1,"plugins":{"../bad":{"values":{}},"bad":{"values":3},"synthetic":{"values":{"number":2.0,"text":"a\u200b","choice":true}}}}`,
		`{"format_version":1,"plugins":{"synthetic":{}}}`,
		`{"format_version":1,"plugins":{"synthetic":{"values":null}}}`,
		`{"format_version":1,"plugins":{"synthetic":{"values":{"number":4},"storage_epoch":null}}}`,
		`{"format_version":1,"plugins":{"synthetic":{"values":{"number":4},"storage_epoch":1.0}}}`,
		`{"format_version":1,"plugins":{"synthetic":[{"number":7},2]}}`,
		`{"format_version":1,"plugins":{"synthetic":{"values":{"number":7},"extra":false}},"extra":true,"extra":false}`,
		`{"format_version":1,"plugins":{"synthetic":{"values":{"number":1,"number":7}}}}`,
		`{"format_version":1,"format_version":2,"plugins":{}}`,
		`{"format_version":1,"revision":3,"revision":4,"plugins":{}}`,
		`[1]`, `{"format_version":1,"padding":"` + strings.Repeat("x", plugins.MaxScriptSettingsBytes) + `"}`,
	}
	for _, existing := range []bool{false, true} {
		entries := map[string]any{}
		for i := 0; i < plugins.MaxScriptSettingsEntries; i++ {
			entries[fmt.Sprintf("entry-%03d", i)] = map[string]any{}
		}
		if existing {
			entries["synthetic"] = map[string]any{"storage_epoch": 2}
			delete(entries, "entry-000")
		}
		raw, err := json.Marshal(map[string]any{"format_version": 1, "plugins": entries})
		if err != nil {
			t.Fatal(err)
		}
		documents = append(documents, string(raw))
	}
	for i, document := range documents {
		for _, operation := range []string{"script_plugin_state", "set_script_settings", "clear_script_data"} {
			add(fmt.Sprintf("document-%d-%s", i, operation), operation, "synthetic", document, json.RawMessage(`{"number":-5,"flag":false,"text":"a\ufe0f"}`), nil)
		}
	}
	for _, values := range []string{`{}`, `{"number":3.0}`, `{"number":11}`, `{"unknown":1}`, `{"z":false,"a":false}`, `{"flag":null}`, `{"text":"😀abc"}`, `{"text":"a\u200b"}`, `{"choice":"unknown"}`, `{"number":18446744073709551615}`} {
		add("values "+values, "set_script_settings", "synthetic", documents[13], json.RawMessage(values), nil)
	}
	for _, operation := range []string{"script_plugin_state", "set_script_settings", "clear_script_data"} {
		for _, id := range []string{"../bad", "missing", "uuid"} {
			add(operation+" "+id, operation, id, "", map[string]any{}, nil)
		}
	}
	for _, operation := range []string{"script_plugin_state", "set_script_settings", "clear_script_data"} {
		add(operation+" no settings declarations", operation, "synthetic", documents[13], map[string]any{}, func(_, root string) {
			writeScriptTestFile(t, filepath.Join(root, "script", "synthetic", "plugin.toml"), []byte(syntheticScriptManifest))
		})
		add(operation+" invalid hook", operation, "synthetic", "", map[string]any{}, func(_, root string) {
			writeScriptTestFile(t, filepath.Join(root, "script", "synthetic", "plugin.toml"), []byte(strings.Replace(syntheticScriptManifest, "['commit']", "['future']", 1)))
		})
		add(operation+" data oversized", operation, "synthetic", "", map[string]any{}, func(_, root string) {
			writeScriptTestFile(t, filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin"), bytes.Repeat([]byte("x"), plugins.MaxScriptStorageBytes+1))
		})
	}
	for _, operation := range []string{"script_plugin_state", "set_script_settings"} {
		add(operation+" search-only data directory", operation, "synthetic", "", map[string]any{}, func(_, root string) {
			path := filepath.Join(root, plugins.ScriptDataDirectory)
			if err := os.Chmod(path, 0100); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(path, 0700) })
		})
	}
	expected := nativePluginResponses(t, requests)
	for i, tc := range cases {
		if !reflect.DeepEqual(tc.response, expected[i]) {
			t.Errorf("%s\nGo: %#v\nRust: %#v", tc.name, tc.response, expected[i])
		}
		if native := read(filepath.Join(tc.root, plugins.ScriptSettingsFile)); !reflect.DeepEqual(tc.settings, native) {
			t.Errorf("%s settings bytes differ: Go %d bytes, Rust %d bytes", tc.name, len(tc.settings.data), len(native.data))
		}
		if native := read(filepath.Join(tc.root, plugins.ScriptDataDirectory, "synthetic.bin")); !reflect.DeepEqual(tc.storage, native) {
			t.Errorf("%s storage bytes differ", tc.name)
		}
	}
	t.Logf("%d 个脚本设置应答与落盘字节对照", len(cases))
}

func TestPluginsScriptSettingsOfficialMatchesRustHostAPI(t *testing.T) {
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	var actual []any
	var requests []map[string]any
	var states [][2]string
	for _, operation := range []string{"script_plugin_state", "set_script_settings", "clear_script_data"} {
		for _, mode := range []string{"explicit", "inferred", "absent", "shadow"} {
			bundle := t.TempDir()
			packs := scriptSettingsFixture(t, bundle, "uuid")
			if err := os.Rename(packs, filepath.Join(bundle, "plugin-packs")); err != nil {
				t.Fatal(err)
			}
			pair := [2]string{t.TempDir(), t.TempDir()}
			states = append(states, pair)
			for i, state := range pair {
				request := map[string]any{"state_root": state, "script_page": i == 0, "action": map[string]any{"operation": operation, "id": "uuid"}}
				if operation == "set_script_settings" {
					request["action"].(map[string]any)["values"] = map[string]any{"number": uint64(7)}
				}
				switch mode {
				case "explicit", "shadow":
					request["plugin_packs"] = filepath.Join(bundle, "plugin-packs")
				case "inferred":
					request["sound_packs"] = filepath.Join(bundle, "sound-packs")
				}
				if mode == "shadow" {
					root := scriptSettingsFixture(t, state, "uuid")
					writeScriptTestFile(t, filepath.Join(root, "script", "uuid", "plugin.toml"), []byte("broken"))
				}
				if i == 0 {
					rust := &pluginsRemoveRustRecorder{}
					raw := pluginCatalogCall(t, request, rust)
					var result any
					if rust.called || json.Unmarshal(raw, &result) != nil {
						t.Fatalf("%s %s: %s", operation, mode, raw)
					}
					actual = append(actual, result)
				} else {
					requests = append(requests, request)
				}
			}
		}
	}
	expected := nativePluginResponses(t, requests)
	for i, result := range actual {
		if !reflect.DeepEqual(result, expected[i]) {
			t.Errorf("official case %d\nGo: %#v\nRust: %#v", i, result, expected[i])
		}
		files := [2][]byte{}
		for j, state := range states[i] {
			data, err := os.ReadFile(filepath.Join(state, "plugins", plugins.ScriptSettingsFile))
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			files[j] = data
		}
		if !bytes.Equal(files[0], files[1]) {
			t.Errorf("official case %d settings bytes differ", i)
		}
	}
	t.Logf("%d 个官方脚本设置应答与落盘字节对照", len(actual))
}

func TestPluginsScriptSettingsUnresolvedParentMatchesRustHostAPI(t *testing.T) {
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	var actual []any
	var requests []map[string]any
	for _, operation := range []string{"script_plugin_state", "set_script_settings", "clear_script_data"} {
		for _, component := range []string{"missing", "linked"} {
			for i := 0; i < 2; i++ {
				state := t.TempDir()
				scriptSettingsFixture(t, state, "synthetic")
				if component == "linked" {
					if err := os.Symlink(t.TempDir(), filepath.Join(state, component)); err != nil {
						t.Fatal(err)
					}
				}
				action := map[string]any{"operation": operation, "id": "synthetic"}
				if operation == "set_script_settings" {
					action["values"] = map[string]any{"number": 7}
				}
				request := map[string]any{"state_root": state + "/" + component + "/..", "action": action}
				if i == 0 {
					rust := &pluginsRemoveRustRecorder{}
					raw := pluginCatalogCall(t, request, rust)
					var result any
					if rust.called || json.Unmarshal(raw, &result) != nil {
						t.Fatalf("unexpected response: %s", raw)
					}
					actual = append(actual, result)
				} else {
					requests = append(requests, request)
				}
			}
		}
	}
	expected := nativePluginResponses(t, requests)
	for i, result := range actual {
		if !reflect.DeepEqual(result, expected[i]) {
			t.Errorf("parent case %d\nGo: %#v\nRust: %#v", i, result, expected[i])
		}
	}
}
