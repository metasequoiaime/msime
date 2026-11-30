//go:build bridge

package plugins

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestScriptRuntimeSnapshotsMatchRust(t *testing.T) {
	if !Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	if runtime.GOOS == "windows" {
		t.Skip("权限和链接矩阵在 Unix 上对照")
	}
	binary := os.Getenv("MSIME_SCRIPT_STORAGE_ORACLE")
	if binary == "" {
		t.Fatal("MSIME_SCRIPT_STORAGE_ORACLE must name the built Rust oracle")
	}
	var requests []map[string]any
	var actual []any
	var names []string
	for _, variant := range []string{"ready", "changed", "missing", "missing module", "unreadable module", "empty module", "hardlinked module", "linked module", "broken manifest", "wrong id", "wrong kind", "data order", "missing data", "unreadable data", "unreadable notice", "disabled", "no capability", "partial capability", "extra granted capability", "bad grant hash", "broken grants", "unknown grants", "grant float revision", "grant revision overflow", "broken settings", "unknown settings", "stored defaults", "stored values", "stored invalid values", "stored floats", "missing root", "root file", "root link", "root search", "readonly root", "missing parent", "linked parent", "missing lock", "linked kind", "official", "official shadow", "official missing", "slots", "revision epoch"} {
		for _, data := range []bool{false, true} {
			root := t.TempDir()
			id := "synthetic"
			if strings.HasPrefix(variant, "official") {
				id = "uuid"
			}
			official := ""
			sourceRoot := root
			if strings.HasPrefix(variant, "official") {
				official = t.TempDir()
				sourceRoot = official
			}
			hash, _ := runtimePackFixture(t, sourceRoot, id, data)
			grants := []ScriptGrant{{ID: id, Hash: hash, Enabled: variant != "disabled", Granted: []string{"provide_commands", "persist_data"}}}
			switch variant {
			case "no capability":
				grants[0].Granted = []string{}
			case "partial capability":
				grants[0].Granted = []string{"persist_data"}
			case "extra granted capability":
				grants[0].Granted = []string{"read_commit", "provide_commands", "persist_data"}
			case "bad grant hash":
				grants[0].Hash = strings.Repeat("a", 64)
			}
			stored := map[string]any{}
			switch variant {
			case "stored defaults":
				stored = map[string]any{"flag": true, "number": int64(3), "text": "合成默认值"}
			case "stored values":
				stored = map[string]any{"flag": false, "number": int64(-7), "text": "合成值"}
			case "stored invalid values":
				stored = map[string]any{"flag": "wrong", "number": uint64(77), "text": "\n", "unknown": "ignored"}
			case "stored floats":
				stored = map[string]any{"number": float64(4)}
			}
			runtimeGrantFixture(t, root, grants, map[string]ScriptPluginSettings{id: {Values: stored, StorageEpoch: 7}})
			pack := filepath.Join(sourceRoot, "script", id)
			manifest := filepath.Join(pack, ManifestName)
			write := func(path, contents string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
					t.Fatal(err)
				}
			}
			remove := func(path string) {
				t.Helper()
				if err := os.RemoveAll(path); err != nil {
					t.Fatal(err)
				}
			}
			link := func(target, path string) {
				t.Helper()
				if err := os.Symlink(target, path); err != nil {
					t.Fatal(err)
				}
			}
			chmod := func(path string, mode os.FileMode) {
				t.Helper()
				if err := os.Chmod(path, mode); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(path, 0700) })
			}
			switch variant {
			case "changed":
				write(filepath.Join(pack, "main.wasm"), "synthetic-changed")
			case "missing":
				remove(pack)
			case "missing module":
				remove(filepath.Join(pack, "main.wasm"))
			case "unreadable module":
				chmod(filepath.Join(pack, "main.wasm"), 0000)
			case "empty module":
				write(filepath.Join(pack, "main.wasm"), "")
			case "hardlinked module":
				if err := os.Link(filepath.Join(pack, "main.wasm"), filepath.Join(t.TempDir(), "linked.wasm")); err != nil {
					t.Fatal(err)
				}
			case "linked module":
				remove(filepath.Join(pack, "main.wasm"))
				outside := filepath.Join(t.TempDir(), "module.wasm")
				write(outside, "synthetic-outside")
				link(outside, filepath.Join(pack, "main.wasm"))
			case "broken manifest":
				write(manifest, "synthetic-invalid")
			case "wrong id":
				raw, _ := os.ReadFile(manifest)
				write(manifest, strings.Replace(string(raw), "id='"+id+"'", "id='other'", 1))
			case "wrong kind":
				raw, _ := os.ReadFile(manifest)
				write(manifest, strings.Replace(string(raw), "kind='script'", "kind='effect'", 1))
			case "data order":
				if data {
					raw, _ := os.ReadFile(manifest)
					edited := strings.Replace(string(raw), "data=['b.bin','a.bin']", "data=['a.bin','b.bin']", 1)
					write(manifest, edited)
					module, _ := os.ReadFile(filepath.Join(pack, "main.wasm"))
					first, _ := os.ReadFile(filepath.Join(pack, "a.bin"))
					second, _ := os.ReadFile(filepath.Join(pack, "b.bin"))
					grants[0].Hash = ScriptContentHash([]byte(edited), module, [][]byte{first, second})
					runtimeGrantFixture(t, root, grants, map[string]ScriptPluginSettings{id: {Values: stored, StorageEpoch: 7}})
				}
			case "missing data":
				if data {
					remove(filepath.Join(pack, "b.bin"))
				}
			case "unreadable data":
				if data {
					chmod(filepath.Join(pack, "a.bin"), 0000)
				}
			case "unreadable notice":
				write(filepath.Join(pack, "README.txt"), "synthetic notice")
				chmod(filepath.Join(pack, "README.txt"), 0000)
			case "broken grants":
				write(filepath.Join(root, ScriptGrantsFile), "synthetic-invalid")
			case "unknown grants":
				write(filepath.Join(root, ScriptGrantsFile), `{"format_version":2}`)
			case "grant float revision":
				raw, _ := os.ReadFile(filepath.Join(root, ScriptGrantsFile))
				write(filepath.Join(root, ScriptGrantsFile), strings.Replace(string(raw), `"revision": 7`, `"revision": 7.0`, 1))
			case "grant revision overflow":
				raw, _ := os.ReadFile(filepath.Join(root, ScriptGrantsFile))
				write(filepath.Join(root, ScriptGrantsFile), strings.Replace(string(raw), `"revision": 7`, `"revision": 9007199254740992`, 1))
			case "broken settings":
				write(filepath.Join(root, ScriptSettingsFile), "synthetic-invalid")
			case "unknown settings":
				write(filepath.Join(root, ScriptSettingsFile), `{"format_version":2}`)
			case "missing root":
				root = filepath.Join(root, "missing")
			case "root file":
				root = manifest
			case "root link":
				alias := filepath.Join(t.TempDir(), "linked")
				link(root, alias)
				root = alias
			case "root search":
				chmod(root, 0111)
			case "readonly root":
				chmod(root, 0500)
			case "missing parent":
				root += "/missing/.."
			case "linked parent":
				link(t.TempDir(), filepath.Join(root, "linked"))
				root += "/linked/.."
			case "missing lock":
				remove(filepath.Join(root, PacksLockFile))
			case "linked kind":
				remove(filepath.Join(root, "script"))
				link(t.TempDir(), filepath.Join(root, "script"))
			case "official shadow":
				runtimePackFixture(t, root, id, !data)
			case "official missing":
				official = ""
			case "slots":
				grants = nil
				for i := range 11 {
					next := fmt.Sprintf("synthetic-%02d", i)
					nextHash, _ := runtimePackFixture(t, root, next, data)
					grants = append(grants, ScriptGrant{ID: next, Hash: nextHash, Enabled: true, Granted: []string{"provide_commands"}})
				}
				runtimeGrantFixture(t, root, grants, nil)
				remove(filepath.Join(root, "script", "synthetic-00"))
				write(filepath.Join(root, "script", "synthetic-01", "main.wasm"), "synthetic-changed")
			case "revision epoch":
				raw, _ := os.ReadFile(filepath.Join(root, ScriptGrantsFile))
				write(filepath.Join(root, ScriptGrantsFile), strings.Replace(string(raw), `"revision_epoch": 3`, `"revision_epoch": 9007199254740991`, 1))
			}
			before := map[string]string{}
			for _, path := range []string{filepath.Join(sourceRoot, ScriptGrantsFile), filepath.Join(sourceRoot, ScriptSettingsFile), filepath.Join(sourceRoot, PacksLockFile), manifest, filepath.Join(pack, "main.wasm")} {
				raw, err := os.ReadFile(path)
				before[path] = fmt.Sprintf("%v:%s", err == nil, raw)
			}
			result, err := LoadScriptRuntime(root, official)
			if err != nil {
				t.Fatal(err)
			}
			for path, expected := range before {
				raw, err := os.ReadFile(path)
				if got := fmt.Sprintf("%v:%s", err == nil, raw); got != expected {
					t.Fatalf("runtime loading wrote %s", filepath.Base(path))
				}
			}
			raw, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var value any
			if err := json.Unmarshal(raw, &value); err != nil {
				t.Fatal(err)
			}
			actual = append(actual, value)
			names = append(names, fmt.Sprintf("%s data=%v", variant, data))
			var builtin any
			if official != "" {
				builtin = official
			}
			requests = append(requests, map[string]any{"root": root, "builtin_packs": builtin})
		}
	}
	input, output := filepath.Join(t.TempDir(), "requests.json"), filepath.Join(t.TempDir(), "responses.json")
	raw, err := json.Marshal(requests)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, raw, 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(binary, "--ignored", "--exact", "compare_runtime", "--nocapture")
	command.Env = append(os.Environ(), "MSIME_SCRIPT_RUNTIME_REQUESTS="+input, "MSIME_SCRIPT_RUNTIME_RESPONSES="+output)
	if log, err := command.CombinedOutput(); err != nil {
		t.Fatalf("Rust runtime oracle: %v %s", err, log)
	}
	raw, err = os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var expected []any
	if err := json.Unmarshal(raw, &expected); err != nil {
		t.Fatal(err)
	}
	if len(expected) != len(actual) {
		t.Fatal("oracle result count changed")
	}
	for i, result := range actual {
		if !reflect.DeepEqual(result, expected[i]) {
			t.Errorf("%s\nGo: %#v\nRust: %#v", names[i], result, expected[i])
		}
	}
	t.Logf("%d 个运行时计划、等待项、字节数组、声明、命令、设置值和代次与 Rust 对照", len(actual))
}
