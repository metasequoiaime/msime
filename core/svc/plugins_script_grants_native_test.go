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
	"time"

	"msime/core/plugins"
)

func TestPluginsScriptGrantsMatchesRustHostAPI(t *testing.T) {
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	type fileState struct {
		present bool
		data    []byte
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
		response any
		root     string
		file     fileState
		reorder  bool
	}
	var cases []comparison
	var requests []map[string]any
	start := time.Now().UnixMicro()
	add := func(name, document string, action map[string]any, prepare func(string, string, map[string]any)) {
		t.Helper()
		states := []string{t.TempDir(), t.TempDir()}
		pair := make([]map[string]any, 0, 2)
		for i, state := range states {
			root := scriptGrantFixture(t, state, "synthetic", "zz")
			if document != "" {
				writeScriptTestFile(t, filepath.Join(root, plugins.ScriptGrantsFile), []byte(document))
			}
			request := map[string]any{"state_root": state, "script_page": i == 0, "action": action}
			if prepare != nil {
				prepare(state, root, request)
			}
			pair = append(pair, request)
		}
		rust := &pluginsRemoveRustRecorder{}
		raw := pluginCatalogCall(t, pair[0], rust)
		var response any
		if rust.called || json.Unmarshal(raw, &response) != nil {
			t.Fatalf("%s unexpected Go response: %s", name, raw)
		}
		cases = append(cases, comparison{name: name, response: response, root: filepath.Join(states[1], "plugins"), file: read(filepath.Join(states[0], "plugins", plugins.ScriptGrantsFile)), reorder: action["operation"] == "reorder_scripts"})
		requests = append(requests, pair[1])
	}
	quote := func(value any) string {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	base := quote(map[string]any{"format_version": 1, "revision": 7, "plugins": []any{scriptGrantRow("synthetic", true, "provide_commands")}})
	readAction := map[string]any{"operation": "script_grants"}
	for _, document := range []string{
		"", "broken", `{}`, `{"format_version":2,"plugins":true}`, `{"format_version":null}`, `{"format_version":1.0}`, `{"format_version":1}`, `{"format_version":1,"revision":null}`, `{"format_version":1,"revision":-1}`, `{"format_version":1,"revision":1.0}`, `{"format_version":1,"revision":9007199254740992}`, `{"format_version":1,"revision_epoch":9007199254740992}`, `{"format_version":1,"revision_epoch":4,"revision":9007199254740991}`, `{"format_version":1,"plugins":null}`, `{"format_version":1,"plugins":{}}`, `[1]`, base,
		`{"format_version":1,"plugins":[{"id":"synthetic","hash":"` + syntheticGrantHash + `","granted":null}]}`,
		`{"format_version":1,"revision":3,"revision":4}`,
		`{"format_version":1,"padding":"` + strings.Repeat("x", plugins.MaxScriptGrantsBytes) + `"}`,
	} {
		for _, action := range []map[string]any{readAction, {"operation": "reorder_scripts", "ids": []string{}}, {"operation": "reorder_scripts", "ids": []string{"synthetic"}}} {
			add(fmt.Sprintf("document-%d-%s", len(cases), action["operation"]), document, action, nil)
		}
	}
	capabilities := []string{"read_composition", "read_commit", "read_candidates", "rewrite_commit", "rerank_candidates", "annotate_candidates", "filter_candidates", "provide_commands", "insert_candidates", "persist_data"}
	for bits := 0; bits < 1<<len(capabilities); bits++ {
		names := []string{}
		for i, name := range capabilities {
			if bits&(1<<i) != 0 {
				names = append(names, name)
			}
		}
		row := scriptGrantRow("synthetic", true, names...)
		add(fmt.Sprintf("capabilities-%d", bits), quote(map[string]any{"format_version": 1, "plugins": []any{row}}), readAction, nil)
	}
	for _, rows := range [][]any{
		{scriptGrantRow("synthetic", true, "future", "provide_commands", "provide_commands")},
		{nil, true, map[string]any{"id": "missing-hash"}, scriptGrantRow("synthetic", true, "provide_commands"), scriptGrantRow("synthetic", false)},
		{[]any{"synthetic", syntheticGrantHash, true, []string{"provide_commands"}}},
		{scriptGrantRow("../outside", true), map[string]any{"id": "synthetic", "hash": strings.Repeat("A", 64)}, scriptGrantRow("synthetic", true, "provide_commands")},
	} {
		add(fmt.Sprintf("filtered rows-%d", len(cases)), quote(map[string]any{"format_version": 1, "plugins": rows}), readAction, nil)
	}
	limitRows := []any{}
	for i := 0; i < plugins.MaxScriptGrantsEntries; i++ {
		limitRows = append(limitRows, nil)
	}
	limitRows = append(limitRows, scriptGrantRow("synthetic", true, "provide_commands"))
	add("raw row cap before filtering", quote(map[string]any{"format_version": 1, "plugins": limitRows}), readAction, nil)
	for _, ids := range [][]string{{"missing"}, {"synthetic", "synthetic"}, {"../outside"}} {
		add("invalid reorder "+quote(ids), base, map[string]any{"operation": "reorder_scripts", "ids": ids}, nil)
	}
	ordered := quote(map[string]any{"format_version": 1, "revision": plugins.MaxScriptRevision - 2, "plugins": []any{scriptGrantRow("synthetic", true, "provide_commands"), scriptGrantRow("second", true, "provide_commands"), scriptGrantRow("third", false)}})
	for _, operation := range []string{"script_grants", "reorder_scripts"} {
		action := map[string]any{"operation": operation}
		if operation == "reorder_scripts" {
			action["ids"] = []string{"second"}
		}
		add(operation+" command conflicts", ordered, action, func(state, _ string, _ map[string]any) {
			scriptGrantFixture(t, state, "second", "zzx")
			scriptUserCommandFixture(t, state, "zzq")
		})
	}
	for _, status := range []string{"invalid", "init", "failed", "slow", "unknown"} {
		add("health "+status, base, readAction, func(_, _ string, request map[string]any) {
			data := t.TempDir()
			writeScriptTestFile(t, filepath.Join(data, plugins.ScriptHealthFile), []byte(quote(map[string]any{"format_version": 1, "plugins": []any{map[string]any{"id": "../diagnostic", "hash": "not-a-hash", "disabled": status}}})))
			request["user_data"] = data
		})
	}
	for _, document := range []string{`broken`, `{"format_version":2}`, `{"format_version":1.0}`, `{"format_version":1,"plugins":null}`, `{"format_version":1,"plugins":[["synthetic","h","init"],["synthetic","h","init"],{"id":"x","hash":"h"}]}`} {
		add("health document "+document, base, readAction, func(_, _ string, request map[string]any) {
			data := t.TempDir()
			writeScriptTestFile(t, filepath.Join(data, plugins.ScriptHealthFile), []byte(document))
			request["user_data"] = data
		})
	}
	for _, mode := range []string{"explicit", "inferred"} {
		document := quote(map[string]any{"format_version": 1, "plugins": []any{scriptGrantRow("uuid", true, "provide_commands")}})
		add("official "+mode, document, readAction, func(_, root string, request map[string]any) {
			bundle := t.TempDir()
			packs := scriptGrantFixture(t, bundle, "uuid", "xx")
			if err := os.Rename(packs, filepath.Join(bundle, "plugin-packs")); err != nil {
				t.Fatal(err)
			}
			writeScriptTestFile(t, filepath.Join(root, "script", "uuid", "plugin.toml"), []byte("broken"))
			if mode == "explicit" {
				request["plugin_packs"] = filepath.Join(bundle, "plugin-packs")
			} else {
				request["sound_packs"] = filepath.Join(bundle, "sound-packs")
			}
		})
	}
	for _, operation := range []string{"script_grants", "reorder_scripts"} {
		action := map[string]any{"operation": operation}
		if operation == "reorder_scripts" {
			action["ids"] = []string{}
		}
		for _, component := range []string{"missing", "linked"} {
			add(operation+" parent "+component, base, action, func(state, _ string, request map[string]any) {
				if component == "linked" {
					if err := os.Symlink(t.TempDir(), filepath.Join(state, component)); err != nil {
						t.Fatal(err)
					}
				}
				request["state_root"] = state + "/" + component + "/.."
			})
		}
		add(operation+" grant file link", base, action, func(_, root string, _ map[string]any) {
			path := filepath.Join(root, plugins.ScriptGrantsFile)
			target := filepath.Join(t.TempDir(), "target.json")
			writeScriptTestFile(t, target, []byte(base))
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, mode := range []string{"parent link", "leaf link", "over budget", "many rows"} {
		add("health "+mode, base, readAction, func(_, _ string, request map[string]any) {
			data := t.TempDir()
			row := map[string]any{"id": "diagnostic", "hash": "h", "disabled": "failed"}
			rows := []any{row}
			if mode == "many rows" {
				for len(rows) < 300 {
					rows = append(rows, row)
				}
			}
			document := quote(map[string]any{"format_version": 1, "plugins": rows})
			if mode == "over budget" {
				document += strings.Repeat(" ", plugins.MaxScriptHealthBytes)
			}
			path := filepath.Join(data, plugins.ScriptHealthFile)
			writeScriptTestFile(t, path, []byte(document))
			switch mode {
			case "parent link":
				alias := filepath.Join(t.TempDir(), "linked")
				if err := os.Symlink(data, alias); err != nil {
					t.Fatal(err)
				}
				data = alias
			case "leaf link":
				if err := os.Rename(path, path+"-moved"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(path+"-moved", path); err != nil {
					t.Fatal(err)
				}
			}
			request["user_data"] = data
		})
	}
	for _, action := range []map[string]any{
		{"operation": "script_grants", "extra": true}, {"operation": "reorder_scripts"}, {"operation": "reorder_scripts", "ids": nil}, {"operation": "reorder_scripts", "ids": []any{"synthetic", 1}},
		{"operation": "reorder_scripts", "ids": []string{}, "extra": true},
	} {
		add("action "+quote(action), base, action, nil)
	}
	expected := nativePluginResponses(t, requests)
	end := time.Now().UnixMicro()
	inWindow := func(value float64) bool { return value >= float64(start) && value <= float64(end) }
	normalizeResponse := func(value any, reorder bool) any {
		if !reorder {
			return value
		}
		envelope := value.(map[string]any)
		if envelope["ok"] == true {
			view := envelope["value"].(map[string]any)
			if revision, ok := view["revision"].(float64); ok && inWindow(revision) {
				view["revision"] = float64(0)
			}
		}
		return envelope
	}
	normalizeFile := func(file fileState, reorder bool) fileState {
		if !reorder || !file.present {
			return file
		}
		var raw map[string]json.RawMessage
		if json.Unmarshal(file.data, &raw) == nil {
			var revision uint64
			if json.Unmarshal(raw["revision"], &revision) == nil && inWindow(float64(revision)) {
				file.data = bytes.Replace(file.data, []byte(fmt.Sprintf(`"revision": %d`, revision)), []byte(`"revision": 0`), 1)
			}
		}
		return file
	}
	for i, tc := range cases {
		nativeFile := read(filepath.Join(tc.root, plugins.ScriptGrantsFile))
		if tc.reorder {
			for j, response := range []any{tc.response, expected[i]} {
				envelope := response.(map[string]any)
				if envelope["ok"] != true {
					continue
				}
				file := tc.file
				if j == 1 {
					file = nativeFile
				}
				var raw struct {
					Revision uint64 `json:"revision"`
				}
				if !file.present || json.Unmarshal(file.data, &raw) != nil || float64(raw.Revision) != envelope["value"].(map[string]any)["revision"] {
					t.Fatalf("%s revision differs between response and file", tc.name)
				}
			}
		}
		actual := normalizeResponse(tc.response, tc.reorder)
		want := normalizeResponse(expected[i], tc.reorder)
		if !reflect.DeepEqual(actual, want) {
			t.Errorf("%s\nGo: %#v\nRust: %#v", tc.name, actual, want)
		}
		native := normalizeFile(nativeFile, tc.reorder)
		goFile := normalizeFile(tc.file, tc.reorder)
		if !reflect.DeepEqual(goFile, native) {
			t.Errorf("%s grant bytes differ: Go %d, Rust %d", tc.name, len(goFile.data), len(native.data))
		}
	}
	t.Logf("%d 个授权读取、排序和状态对照；只归一化测试时间窗口内的微秒代次", len(cases))
}
