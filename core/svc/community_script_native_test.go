//go:build bridge

package svc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"msime/core/plugins"
)

func TestCommunityScriptPackUnresolvedParentMatchesRust(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("链接路径拒绝在 Unix 上对照")
	}
	validator := scriptPackageEngine(t)
	for _, kind := range []plugins.Kind{plugins.Script, plugins.Effect} {
		for _, component := range []string{"missing", "linked"} {
			t.Run(string(kind)+"/"+component, func(t *testing.T) {
				var state string
				if kind == plugins.Script {
					source, _ := nativeScriptSource(t, "plain")
					state = filepath.Dir(filepath.Dir(filepath.Dir(source)))
				} else {
					state = communityPluginFixture(t, kind)
				}
				if component == "linked" {
					if err := os.Symlink(t.TempDir(), filepath.Join(state, component)); err != nil {
						t.Fatal(err)
					}
				}
				// 保留原始组件，使不存在的父路径和链接不能因词法清理而被跳过。
				unresolved := state + "/" + component + "/.."
				directory := t.TempDir()
				action := map[string]any{"operation": "plugin_pack_preview", "kind": kind, "plugin_id": "synthetic"}
				raw := communityPluginCall(t, &Deps{Rust: skinResourcesRustMustNotRun{}, ScriptModuleValidator: validator}, directory, unresolved, action)
				var actual map[string]any
				if err := json.Unmarshal(raw, &actual); err != nil || actual["ok"] != false {
					t.Fatalf("parent path accepted: %s (%v)", raw, err)
				}
				expected := nativePluginResponse(t, "msime_client_community", map[string]any{"directory": directory, "state_root": unresolved, "action": action})
				if !reflect.DeepEqual(actual, expected) {
					t.Fatalf("parent path Go=%#v Rust=%#v", actual, expected)
				}
			})
		}
	}
}

func TestCommunityScriptRoundTripUsesRealEngine(t *testing.T) {
	exerciseCommunityScriptRoundTrip(t, scriptPackageEngine(t))
}

func TestCommunityScriptGoArchivesInstallWithRust(t *testing.T) {
	validator := scriptPackageEngine(t)
	for _, variant := range []string{"plain", "storage", "rewrite"} {
		source, _ := nativeScriptSource(t, variant)
		root := filepath.Dir(filepath.Dir(source))
		packed, err := (plugins.Reader{ScriptValidator: validator}).PackCommunity(root, plugins.Script, "synthetic")
		if err != nil {
			t.Fatal(err)
		}
		state := filepath.Dir(root)
		native := nativePluginRequest(t, "msime_client_community", map[string]any{"directory": t.TempDir(), "state_root": state, "action": map[string]any{"operation": "plugin_pack_preview", "kind": "script", "plugin_id": "synthetic"}})
		raw, err := json.Marshal(packed.Preview)
		if err != nil {
			t.Fatal(err)
		}
		var preview map[string]any
		if err := json.Unmarshal(raw, &preview); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s archive sizes Go=%v Rust=%v", variant, preview["size"], native["size"])
		delete(preview, "size")
		delete(native, "size")
		if !reflect.DeepEqual(preview, native) {
			t.Fatalf("%s preview metadata Go=%#v Rust=%#v", variant, preview, native)
		}
		archive := filepath.Join(t.TempDir(), "package.zip")
		if err := os.WriteFile(archive, packed.Archive, 0600); err != nil {
			t.Fatal(err)
		}
		installed := nativePluginRequest(t, "msime_client_plugins", map[string]any{"state_root": t.TempDir(), "script_page": true, "action": map[string]string{"operation": "import", "source": archive}})
		checked, err := (plugins.Reader{ScriptValidator: validator}).ReadArchiveBytes(packed.Archive)
		if err != nil {
			t.Fatal(err)
		}
		raw, err = json.Marshal(checked.Summary)
		if err != nil {
			t.Fatal(err)
		}
		var summary map[string]any
		if err := json.Unmarshal(raw, &summary); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(summary, installed) {
			t.Fatalf("%s archive summary Go=%#v Rust=%#v", variant, summary, installed)
		}
	}
}
