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

	"msime/core/base/text"
	"msime/core/plugins"
)

type removalFileState struct {
	Present  bool
	Kind     string
	Mode     uint32
	Readable bool
	Data     []byte
}

type removalState struct {
	Grants, Settings, Data, Pack, Kind removalFileState
	OldDirectories                     int
	Lock                               bool
}

func removalFile(path string) removalFileState {
	info, err := os.Lstat(path)
	if err != nil {
		return removalFileState{}
	}
	state := removalFileState{Present: true, Mode: uint32(info.Mode().Perm()), Kind: "other"}
	switch {
	case info.Mode().IsRegular():
		state.Kind = "file"
		state.Data, err = os.ReadFile(path)
		state.Readable = err == nil
	case info.IsDir():
		state.Kind = "directory"
	case info.Mode()&os.ModeSymlink != 0:
		state.Kind = "link"
	}
	return state
}

func removalSnapshot(root, kind, id string) removalState {
	parent := filepath.Join(root, kind)
	state := removalState{
		Grants: removalFile(filepath.Join(root, plugins.ScriptGrantsFile)), Settings: removalFile(filepath.Join(root, plugins.ScriptSettingsFile)),
		Data: removalFile(filepath.Join(root, plugins.ScriptDataDirectory, id+".bin")), Pack: removalFile(filepath.Join(parent, id)), Kind: removalFile(parent),
		Lock: removalFile(filepath.Join(root, pluginPacksLock)).Present,
	}
	entries, err := os.ReadDir(parent)
	if err != nil && !os.IsNotExist(err) {
		state.OldDirectories = -1
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".old-"+id+"-") {
			state.OldDirectories++
		}
	}
	return state
}

func TestPluginsRemoveMatchesRustHostAPI(t *testing.T) {
	if !plugins.Script.Supported() {
		t.Skip("脚本删除对照需要桌面 Host API")
	}
	type comparison struct {
		name, root, kind, id string
		response             any
		state                removalState
	}
	var cases []comparison
	var requests []map[string]any
	start := time.Now().UnixMicro()
	add := func(name string, action map[string]any, prepare func(string, string, string, string, map[string]any)) {
		t.Helper()
		id, _ := action["id"].(string)
		if !text.SafeID(id) {
			id = "synthetic"
		}
		kind, _ := action["kind"].(string)
		if !plugins.Kind(kind).Supported() {
			kind = "script"
		}
		pair := []map[string]any{}
		roots := []string{}
		for i := 0; i < 2; i++ {
			state, root := scriptRemovalFixture(t, id)
			if kind != "script" {
				writeScriptTestFile(t, filepath.Join(root, kind, id, "payload.txt"), []byte("synthetic-package"))
			}
			request := map[string]any{"state_root": state, "action": action}
			if prepare != nil {
				prepare(state, root, kind, id, request)
			}
			pair = append(pair, request)
			roots = append(roots, root)
			t.Cleanup(func() {
				_ = os.Chmod(root, 0700)
				parent := filepath.Join(root, kind)
				_ = os.Chmod(parent, 0700)
				entries, _ := os.ReadDir(parent)
				for _, entry := range entries {
					if entry.IsDir() {
						_ = os.Chmod(filepath.Join(parent, entry.Name()), 0700)
					}
				}
			})
		}
		rust := &pluginsRemoveRustRecorder{}
		raw := pluginCatalogCall(t, pair[0], rust)
		var response any
		if rust.called || json.Unmarshal(raw, &response) != nil {
			t.Fatalf("%s unexpected Go response: %s", name, raw)
		}
		cases = append(cases, comparison{name: name, root: roots[1], kind: kind, id: id, response: response, state: removalSnapshot(roots[0], kind, id)})
		requests = append(requests, pair[1])
	}
	action := func(kind, id string) map[string]any {
		return map[string]any{"operation": "remove", "kind": kind, "id": id}
	}
	for _, grants := range []string{"base", "missing", "broken", "unknown", "no target", "future revision"} {
		for _, settings := range []string{"base", "missing", "broken", "unknown", "directory", "epoch max"} {
			for _, pack := range []string{"directory", "file", "missing", "kind missing", "kind file"} {
				add(grants+" / "+settings+" / "+pack, action("script", "synthetic"), func(_, root, kind, id string, _ map[string]any) {
					switch grants {
					case "missing":
						if err := os.Remove(filepath.Join(root, plugins.ScriptGrantsFile)); err != nil {
							t.Fatal(err)
						}
					case "broken", "unknown", "future revision":
						body := "broken"
						if grants == "unknown" {
							body = `{"format_version":2,"plugins":true}`
						}
						if grants == "future revision" {
							body = `{"format_version":1,"revision":9007199254740992,"plugins":[]}`
						}
						writeScriptTestFile(t, filepath.Join(root, plugins.ScriptGrantsFile), []byte(body))
					case "no target":
						writeGrantDocument(t, root, 7, []any{scriptGrantRow("other", false)})
					}
					switch settings {
					case "missing":
						if err := os.Remove(filepath.Join(root, plugins.ScriptSettingsFile)); err != nil {
							t.Fatal(err)
						}
					case "broken", "unknown", "epoch max":
						body := "broken"
						if settings == "unknown" {
							body = `{"format_version":2,"plugins":true}`
						}
						if settings == "epoch max" {
							body = `{"format_version":1,"revision":9007199254740991,"plugins":{"synthetic":{"values":{"number":5},"storage_epoch":18446744073709551615}}}`
						}
						writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), []byte(body))
					case "directory":
						if err := os.Remove(filepath.Join(root, plugins.ScriptSettingsFile)); err != nil {
							t.Fatal(err)
						}
						if err := os.Mkdir(filepath.Join(root, plugins.ScriptSettingsFile), 0700); err != nil {
							t.Fatal(err)
						}
					}
					parent := filepath.Join(root, kind)
					path := filepath.Join(parent, id)
					switch pack {
					case "file", "missing":
						if err := os.RemoveAll(path); err != nil {
							t.Fatal(err)
						}
						if pack == "file" {
							writeScriptTestFile(t, path, []byte("synthetic-stray-file"))
						}
					case "kind missing", "kind file":
						if err := os.RemoveAll(parent); err != nil {
							t.Fatal(err)
						}
						if pack == "kind file" {
							writeScriptTestFile(t, parent, []byte("synthetic-stray-kind"))
						}
					}
				})
			}
		}
	}
	for _, kind := range []string{"sound", "music", "command_table", "effect", "phrase_table", "helpcode", "wordbook", "symbol_set"} {
		add("data "+kind, action(kind, "synthetic"), nil)
	}
	for _, entry := range [][2]string{{"script", "uuid"}, {"phrase_table", "latex-symbols"}, {"sound", "default"}, {"music", "msime-music-lofi"}, {"unknown", "synthetic"}, {"script", "../outside"}, {"unknown", "../outside"}} {
		add("identity "+entry[0]+"/"+entry[1], action(entry[0], entry[1]), nil)
	}
	for _, revision := range []uint64{7, plugins.MaxScriptRevision - 1} {
		add(fmt.Sprintf("authorization generation %d", revision), action("script", "synthetic"), func(_, root, _, id string, _ map[string]any) {
			writeGrantDocument(t, root, revision, []any{scriptGrantRow(id, true, "persist_data")})
		})
	}
	for _, mode := range []string{"pack unreadable", "kind search missing", "root readonly", "grant unreadable", "data directory link", "pack link", "kind link", "missing parent", "linked parent"} {
		add(mode, action("script", "synthetic"), func(state, root, kind, id string, request map[string]any) {
			parent := filepath.Join(root, kind)
			path := filepath.Join(parent, id)
			switch mode {
			case "pack unreadable":
				if err := os.Chmod(path, 0); err != nil {
					t.Fatal(err)
				}
			case "kind search missing":
				if err := os.RemoveAll(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(parent, 0100); err != nil {
					t.Fatal(err)
				}
			case "root readonly":
				writeScriptTestFile(t, filepath.Join(root, pluginPacksLock), nil)
				if err := os.Chmod(root, 0500); err != nil {
					t.Fatal(err)
				}
			case "grant unreadable":
				if err := os.Chmod(filepath.Join(root, plugins.ScriptGrantsFile), 0); err != nil {
					t.Fatal(err)
				}
			case "data directory link":
				data := filepath.Join(root, plugins.ScriptDataDirectory)
				if err := os.RemoveAll(data); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(t.TempDir(), data); err != nil {
					t.Fatal(err)
				}
			case "pack link", "kind link":
				if mode == "kind link" {
					path = parent
				}
				if err := os.RemoveAll(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(t.TempDir(), path); err != nil {
					t.Fatal(err)
				}
			case "missing parent", "linked parent":
				component := "missing"
				if mode == "linked parent" {
					component = "linked"
					if err := os.Symlink(t.TempDir(), filepath.Join(state, component)); err != nil {
						t.Fatal(err)
					}
				}
				request["state_root"] = state + "/" + component + "/.."
			}
		})
	}
	for _, bad := range []map[string]any{
		{"operation": "remove"}, {"operation": "remove", "kind": "script"}, {"operation": "remove", "id": "synthetic"},
		{"operation": "remove", "kind": "script", "id": nil}, {"operation": "remove", "kind": "script", "id": "synthetic", "extra": true},
	} {
		add(fmt.Sprintf("bad action %d", len(cases)), bad, nil)
	}
	expected := nativePluginResponses(t, requests)
	end := time.Now().UnixMicro()
	normalize := func(file removalFileState) removalFileState {
		if file.Kind != "file" || !file.Readable {
			return file
		}
		var document map[string]json.RawMessage
		if json.Unmarshal(file.Data, &document) == nil {
			var revision uint64
			if json.Unmarshal(document["revision"], &revision) == nil && revision >= uint64(start) && revision <= uint64(end) {
				file.Data = bytes.Replace(file.Data, []byte(fmt.Sprintf(`"revision": %d`, revision)), []byte(`"revision": 0`), 1)
			}
		}
		return file
	}
	for i, tc := range cases {
		if !reflect.DeepEqual(tc.response, expected[i]) {
			t.Errorf("%s\nGo: %#v\nRust: %#v", tc.name, tc.response, expected[i])
		}
		actual, native := tc.state, removalSnapshot(tc.root, tc.kind, tc.id)
		actual.Grants, native.Grants = normalize(actual.Grants), normalize(native.Grants)
		if !reflect.DeepEqual(actual, native) {
			t.Errorf("%s state differs\nGo: %#v\nRust: %#v", tc.name, actual, native)
		}
	}
	t.Logf("%d 个删除应答及授权、设置、存储、包和残留状态与 Rust 对照", len(cases))
}
