package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/plugins"
	"msime/core/wire"
)

func pluginCatalogCall(t *testing.T, request map[string]any, rust *pluginsRemoveRustRecorder) []byte {
	return pluginCatalogCallWithValidator(t, request, rust, nil)
}

type catalogScriptValidator struct{}

func (catalogScriptValidator) ValidateScriptModule([]byte, []string, []string, uint32) (string, error) {
	return "", nil
}

func pluginCatalogCallWithValidator(t *testing.T, request map[string]any, rust *pluginsRemoveRustRecorder, validator ScriptModuleValidator) []byte {
	t.Helper()
	c := wire.New(wire.Options{})
	defer c.Close()
	pluginsRegister(c, &Deps{Rust: rust, ScriptModuleValidator: validator})
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	response, err := c.Call(context.Background(), "plugins", data)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func TestPluginsCatalogScriptPageWithoutValidatorDoesNotUseRust(t *testing.T) {
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	state := t.TempDir()
	rust := &pluginsRemoveRustRecorder{}
	core := wire.New(wire.Options{})
	defer core.Close()
	pluginsRegister(core, &Deps{Rust: rust})
	request := map[string]any{"state_root": state, "script_page": true, "action": map[string]any{"operation": "catalog"}}
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := core.Call(context.Background(), "plugins", data)
	if err != nil || string(raw) != `{"error":"engine_unavailable","ok":false}` || rust.called {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, rust.called)
	}
}

func TestPluginsCatalogEightKindsUseGoWithoutWrites(t *testing.T) {
	for _, kind := range []plugins.Kind{plugins.Sound, plugins.Music, plugins.CommandTable, plugins.Effect, plugins.PhraseTable, plugins.Helpcode, plugins.Wordbook, plugins.SymbolSet} {
		state := communityPluginFixture(t, kind)
		rust := &pluginsRemoveRustRecorder{}
		response := pluginCatalogCall(t, map[string]any{"state_root": state, "action": map[string]string{"operation": "catalog"}}, rust)
		var answer struct {
			OK    bool            `json:"ok"`
			Value plugins.Catalog `json:"value"`
		}
		if json.Unmarshal(response, &answer) != nil || !answer.OK || len(answer.Value.Packages) != 1 || len(answer.Value.Issues) != 0 || rust.called {
			t.Fatalf("%s: %s Rust=%v", kind, response, rust.called)
		}
		if answer.Value.Packages[0]["id"] != "synthetic" {
			t.Fatalf("invalid summary: %s", response)
		}
		if _, err := os.Stat(filepath.Join(state, "plugins", pluginPacksLock)); !os.IsNotExist(err) {
			t.Fatal("catalog created a write lock")
		}
	}
	state := t.TempDir()
	response := pluginCatalogCall(t, map[string]any{"state_root": state, "action": map[string]string{"operation": "catalog"}}, &pluginsRemoveRustRecorder{})
	if !bytes.Contains(response, []byte(`"packages":[]`)) || !bytes.Contains(response, []byte(`"issues":[]`)) {
		t.Fatalf("empty: %s", response)
	}
	if _, err := os.Stat(filepath.Join(state, "plugins")); !os.IsNotExist(err) {
		t.Fatal("empty catalog created root")
	}
	response = pluginCatalogCall(t, map[string]any{"state_root": state, "action": map[string]any{"operation": "catalog", "extra": true}}, &pluginsRemoveRustRecorder{})
	if !bytes.Contains(response, []byte(`"ok":true`)) || !bytes.Contains(response, []byte(`"issues":[]`)) {
		t.Fatalf("unit catalog action rejected an ignored field: %s", response)
	}
}

const syntheticScriptManifest = "schema_version=2\nkind='script'\nid='synthetic'\nname='合成'\nversion='1'\nlicense='MIT'\n[script]\nabi=1\nmodule='main.wasm'\nhooks=['commit']\n"

func TestPluginsCatalogScriptFilteringAndBoundary(t *testing.T) {
	state := t.TempDir()
	path := filepath.Join(state, "plugins", "script", "synthetic")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	for _, complete := range []bool{false, true} {
		manifest := "schema_version=2\nkind=\"script\"\n"
		if complete {
			manifest = syntheticScriptManifest
			if err := os.WriteFile(filepath.Join(path, "main.wasm"), []byte{1}, 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(path, "plugin.toml"), []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}
		for _, scripts := range []bool{false, true} {
			rust := &pluginsRemoveRustRecorder{}
			response := pluginCatalogCall(t, map[string]any{"state_root": state, "script_page": scripts, "action": map[string]string{"operation": "catalog"}}, rust)
			if scripts && plugins.Script.Supported() {
				if string(response) != `{"error":"engine_unavailable","ok":false}` || rust.called {
					t.Fatalf("missing validator complete=%v response=%s Rust=%v", complete, response, rust.called)
				}
				validated := &pluginsRemoveRustRecorder{}
				response = pluginCatalogCallWithValidator(t, map[string]any{"state_root": state, "script_page": true, "action": map[string]string{"operation": "catalog"}}, validated, catalogScriptValidator{})
				if validated.called {
					t.Fatalf("validator complete=%v reached Rust: %s", complete, response)
				}
				if !complete && !bytes.Contains(response, []byte("id 必须是字符串")) {
					t.Fatalf("missing Go declaration issue: %s", response)
				}
				continue
			}
			if !scripts && (!bytes.Contains(response, []byte(`"issues":[]`)) || !bytes.Contains(response, []byte(`"packages":[]`))) {
				t.Fatalf("script entries not filtered: %s", response)
			}
		}
	}
}
