//go:build bridge

package svc

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"msime/core/engine"
	"msime/core/plugins"
)

func TestPluginsSetScriptGrantMatchesRustHostAPI(t *testing.T) {
	if !plugins.Script.Supported() {
		t.Skip("脚本授权对照需要桌面 Host API")
	}
	libraryPath := os.Getenv("MSIME_ENGINE_LIB")
	if libraryPath == "" {
		t.Fatal("MSIME_ENGINE_LIB must name an Engine with ABI 1.15 and scripts")
	}
	validator, err := engine.Open(libraryPath)
	if err != nil {
		t.Fatal(err)
	}
	module, err := os.ReadFile(filepath.Join("..", "..", "crates", "engine-capi", "tests", "fixtures", "script-validation-trap-init.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	if detail, err := validator.ValidateScriptModule(module, nil, []string{"commit"}, 16); err != nil || detail != "" {
		t.Fatalf("real module validation is required: detail=%s err=%v", detail, err)
	}
	type comparison struct {
		name, root, id string
		response       any
		state          removalState
	}
	var cases []comparison
	var requests []map[string]any
	start := time.Now().UnixMicro()
	add := func(name string, prepare func(string, string, map[string]any)) {
		t.Helper()
		var pair []map[string]any
		var roots []string
		for range 2 {
			state := t.TempDir()
			root, hash := grantSetFixture(t, state, "synthetic", "[]", module)
			request := grantSetRequest(state, "synthetic", hash, true, nil)
			if prepare != nil {
				prepare(state, root, request)
			}
			pair = append(pair, request)
			roots = append(roots, root)
		}
		var response any
		if raw := callGrantSet(t, pair[0], validator); json.Unmarshal(raw, &response) != nil {
			t.Fatalf("%s: invalid response %s", name, raw)
		}
		id, _ := pair[0]["action"].(map[string]any)["id"].(string)
		if id != "uuid" {
			id = "synthetic"
		}
		cases = append(cases, comparison{name: name, root: roots[1], id: id, response: response, state: removalSnapshot(roots[0], "script", id)})
		requests = append(requests, pair[1])
	}
	for _, enabled := range []bool{false, true} {
		for _, grants := range []string{"missing", "broken", "unknown", "existing", "future", "full", "stale"} {
			for _, settings := range []string{"missing", "broken", "unknown", "base"} {
				for _, storage := range []bool{false, true} {
					add(fmt.Sprintf("%v / %s / %s / storage=%v", enabled, grants, settings, storage), func(_, root string, request map[string]any) {
						action := request["action"].(map[string]any)
						action["enabled"] = enabled
						switch grants {
						case "broken":
							writeScriptTestFile(t, filepath.Join(root, plugins.ScriptGrantsFile), []byte("broken"))
						case "unknown":
							writeScriptTestFile(t, filepath.Join(root, plugins.ScriptGrantsFile), []byte(`{"format_version":2,"plugins":true}`))
						case "existing", "future":
							revision := uint64(7)
							if grants == "future" {
								revision = plugins.MaxScriptRevision - 1
							}
							row := scriptGrantRow("synthetic", true, "persist_data")
							row["hash"] = action["hash"]
							writeGrantDocument(t, root, revision, []any{row})
						case "full", "stale":
							var rows []any
							for i := range plugins.MaxScriptGrantsEntries {
								id := fmt.Sprintf("other%d", i)
								rows = append(rows, scriptGrantRow(id, false))
								if grants == "full" {
									writeScriptTestFile(t, filepath.Join(root, "script", id, "marker"), nil)
								}
							}
							writeGrantDocument(t, root, 7, rows)
						}
						switch settings {
						case "broken":
							writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), []byte("broken"))
						case "unknown":
							writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), []byte(`{"format_version":2,"plugins":true}`))
						case "base":
							writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), []byte(`{"format_version":1,"revision":7,"plugins":{"synthetic":{"values":{"number":5},"storage_epoch":2}}}`))
						}
						if storage {
							writeScriptTestFile(t, filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin"), []byte("synthetic-storage"))
						}
					})
				}
			}
		}
	}
	for _, granted := range [][]string{{"read_commit"}, {"rewrite_commit"}, {"future"}, {"future", "another"}} {
		add("granted "+strings.Join(granted, ","), func(_, _ string, request map[string]any) { request["action"].(map[string]any)["granted"] = granted })
	}
	for _, fixture := range []string{"storage", "rewrite"} {
		binary, err := os.ReadFile(filepath.Join("..", "..", "crates", "engine-capi", "tests", "fixtures", "script-validation-"+fixture+".wasm"))
		if err != nil {
			t.Fatal(err)
		}
		permissions := "['read_commit','persist_data']"
		if fixture == "rewrite" {
			permissions = "['read_commit','rewrite_commit']"
		}
		for _, granted := range [][]string{{}, {"read_commit"}, {"persist_data"}, {"rewrite_commit"}, {"persist_data", "read_commit", "read_commit"}, {"rewrite_commit", "read_commit"}} {
			for _, enabled := range []bool{false, true} {
				add(fmt.Sprintf("%s module enabled=%v grant=%v", fixture, enabled, granted), func(state, root string, request map[string]any) {
					_, hash := grantSetFixture(t, state, "synthetic", permissions, binary)
					action := request["action"].(map[string]any)
					action["hash"], action["enabled"], action["granted"] = hash, enabled, granted
					writeScriptTestFile(t, filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin"), []byte("synthetic-storage"))
					writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), []byte(`{"format_version":1,"revision":7,"plugins":{"synthetic":{"values":{"number":5},"storage_epoch":2}}}`))
				})
			}
		}
	}
	for _, name := range []string{"stale hash", "invalid module", "stale invalid module", "id mismatch", "missing pack", "kind file", "kind link", "grant link", "data directory", "official", "official unavailable", "malformed", "duplicate capabilities"} {
		add(name, func(state, root string, request map[string]any) {
			action := request["action"].(map[string]any)
			pack := filepath.Join(root, "script", "synthetic")
			switch name {
			case "stale hash":
				action["hash"] = "stale"
			case "invalid module", "stale invalid module":
				_, hash := grantSetFixture(t, state, "synthetic", "[]", []byte("not-wasm"))
				action["hash"] = hash
				if name == "stale invalid module" {
					action["hash"] = "stale"
				}
			case "id mismatch":
				writeScriptTestFile(t, filepath.Join(pack, "plugin.toml"), []byte(strings.Replace(syntheticScriptManifest, "id='synthetic'", "id='other'", 1)))
			case "missing pack":
				if err := os.RemoveAll(pack); err != nil {
					t.Fatal(err)
				}
			case "kind file", "kind link":
				parent := filepath.Dir(pack)
				if err := os.RemoveAll(parent); err != nil {
					t.Fatal(err)
				}
				if name == "kind file" {
					writeScriptTestFile(t, parent, []byte("synthetic-file"))
				} else if err := os.Symlink(t.TempDir(), parent); err != nil {
					t.Fatal(err)
				}
			case "grant link":
				if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), filepath.Join(root, plugins.ScriptGrantsFile)); err != nil {
					t.Fatal(err)
				}
			case "data directory":
				if err := os.MkdirAll(filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin"), 0700); err != nil {
					t.Fatal(err)
				}
			case "official":
				official := t.TempDir()
				_, hash := grantSetFixture(t, official, "uuid", "[]", module)
				request["plugin_packs"] = filepath.Join(official, "plugins")
				action["id"], action["hash"] = "uuid", hash
			case "official unavailable":
				action["id"] = "uuid"
			case "malformed":
				delete(action, "hash")
			case "duplicate capabilities":
				action["granted"] = []string{"read_commit", "read_commit"}
			}
		})
	}
	for _, count := range []int{7, 8, 9} {
		add(fmt.Sprintf("enabled count %d", count), func(_, root string, _ map[string]any) {
			var rows []any
			for i := range count {
				id := fmt.Sprintf("other%d", i)
				rows = append(rows, scriptGrantRow(id, true))
				writeScriptTestFile(t, filepath.Join(root, "script", id, "marker"), nil)
			}
			writeGrantDocument(t, root, 7, rows)
		})
	}
	for _, wrongHash := range []bool{false, true} {
		add(fmt.Sprintf("ordered data wrong hash %v", wrongHash), func(_, root string, request map[string]any) {
			path := filepath.Join(root, "script", "synthetic", plugins.ManifestName)
			manifest, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			manifest = append(manifest, []byte("data=['b.bin','a.bin']\n")...)
			writeScriptTestFile(t, path, manifest)
			writeScriptTestFile(t, filepath.Join(root, "script", "synthetic", "b.bin"), []byte("synthetic-b"))
			writeScriptTestFile(t, filepath.Join(root, "script", "synthetic", "a.bin"), []byte("synthetic-a"))
			data := [][]byte{[]byte("synthetic-b"), []byte("synthetic-a")}
			if wrongHash {
				data[0], data[1] = data[1], data[0]
			}
			request["action"].(map[string]any)["hash"] = plugins.ScriptContentHash(manifest, module, data)
		})
	}
	for _, mode := range []string{"search-only kind", "unreadable pack", "readonly root", "unreadable grants", "linked data parent"} {
		add(mode, func(_, root string, _ map[string]any) {
			t.Cleanup(func() {
				_ = os.Chmod(root, 0700)
				_ = os.Chmod(filepath.Join(root, "script"), 0700)
				_ = os.Chmod(filepath.Join(root, "script", "synthetic"), 0700)
			})
			switch mode {
			case "search-only kind":
				if err := os.Chmod(filepath.Join(root, "script"), 0100); err != nil {
					t.Fatal(err)
				}
			case "unreadable pack":
				if err := os.Chmod(filepath.Join(root, "script", "synthetic"), 0); err != nil {
					t.Fatal(err)
				}
			case "readonly root":
				writeScriptTestFile(t, filepath.Join(root, pluginPacksLock), nil)
				if err := os.Chmod(root, 0500); err != nil {
					t.Fatal(err)
				}
			case "unreadable grants":
				writeGrantDocument(t, root, 7, []any{scriptGrantRow("synthetic", true)})
				if err := os.Chmod(filepath.Join(root, plugins.ScriptGrantsFile), 0); err != nil {
					t.Fatal(err)
				}
			case "linked data parent":
				data := t.TempDir()
				writeScriptTestFile(t, filepath.Join(data, "synthetic.bin"), []byte("synthetic-external"))
				if err := os.Symlink(data, filepath.Join(root, plugins.ScriptDataDirectory)); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	large := append([]byte(nil), module...)
	padding := make([]byte, plugins.MaxScriptModuleBytes-len(module)-5)
	large = append(large, 0)
	large = binary.AppendUvarint(large, uint64(len(padding)))
	large = append(large, padding...)
	for _, stale := range []bool{false, true} {
		add(fmt.Sprintf("memory stale other %v", stale), func(state, root string, request map[string]any) {
			_, hash := grantSetFixture(t, state, "synthetic", "[]", large)
			request["action"].(map[string]any)["hash"] = hash
			_, otherHash := grantSetFixture(t, state, "other", "[]", large)
			if stale {
				otherHash = syntheticGrantHash
			}
			writeGrantDocument(t, root, 7, []any{map[string]any{"id": "other", "hash": otherHash, "enabled": true, "granted": []string{}}})
		})
	}
	// 两个默认 16 页模块各为 251392 字节时，运行时总账恰好为 64 MiB；多一个模块字节就越界。
	for _, moduleBytes := range []int{251392, 251393} {
		add(fmt.Sprintf("exact memory boundary %d", moduleBytes), func(state, root string, request map[string]any) {
			padded := append([]byte(nil), module...)
			padding := make([]byte, moduleBytes-len(module)-4)
			padded = append(padded, 0)
			padded = binary.AppendUvarint(padded, uint64(len(padding)))
			padded = append(padded, padding...)
			if len(padded) != moduleBytes {
				t.Fatalf("invalid synthetic size %d", len(padded))
			}
			_, hash := grantSetFixture(t, state, "synthetic", "[]", padded)
			request["action"].(map[string]any)["hash"] = hash
			_, otherHash := grantSetFixture(t, state, "other", "[]", padded)
			writeGrantDocument(t, root, 7, []any{map[string]any{"id": "other", "hash": otherHash, "enabled": true, "granted": []string{}}})
		})
	}
	expected := nativePluginResponses(t, requests)
	end := time.Now().UnixMicro()
	normalizeFile := func(file removalFileState) removalFileState {
		var document struct {
			Revision uint64 `json:"revision"`
		}
		if file.Readable && json.Unmarshal(file.Data, &document) == nil && document.Revision >= uint64(start) && document.Revision <= uint64(end) {
			file.Data = bytes.Replace(file.Data, []byte(fmt.Sprintf(`"revision": %d`, document.Revision)), []byte(`"revision": 0`), 1)
		}
		return file
	}
	normalizeResponse := func(response any, file removalFileState) {
		object, _ := response.(map[string]any)
		value, _ := object["value"].(map[string]any)
		if value == nil {
			return
		}
		var document struct {
			Revision uint64 `json:"revision"`
		}
		if json.Unmarshal(file.Data, &document) != nil || value["revision"] != float64(document.Revision) {
			t.Fatal("response revision differs from authorization file")
		}
		if document.Revision >= uint64(start) && document.Revision <= uint64(end) {
			value["revision"] = float64(0)
		}
	}
	for i, tc := range cases {
		native := removalSnapshot(tc.root, "script", tc.id)
		normalizeResponse(tc.response, tc.state.Grants)
		normalizeResponse(expected[i], native.Grants)
		if !reflect.DeepEqual(tc.response, expected[i]) {
			t.Errorf("%s\nGo: %#v\nRust: %#v", tc.name, tc.response, expected[i])
		}
		actual := tc.state
		actual.Grants, native.Grants = normalizeFile(actual.Grants), normalizeFile(native.Grants)
		if !reflect.DeepEqual(actual, native) {
			t.Errorf("%s state differs\nGo: %#v\nRust: %#v", tc.name, actual, native)
		}
	}
	t.Logf("%d 个授权事务的完整应答、授权、设置、存储及包状态与 Rust 对照", len(cases))
}
