package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/plugins"
	"msime/core/wire"
)

func TestPluginsAuthoringLoadWordbookUsesGo(t *testing.T) {
	stateRoot := t.TempDir()
	packageRoot := filepath.Join(stateRoot, "plugins", "wordbook", "synthetic")
	if err := os.MkdirAll(packageRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nkind = \"wordbook\"\nid = \"synthetic\"\nname = \"合成词书\"\nversion = \"1\"\nlicense = \"CC0-1.0\"\nauthor = \"测试作者\"\ndescription = \"合成说明\"\n[wordbook]\nfile = \"words.tsv\"\n"
	if err := os.WriteFile(filepath.Join(packageRoot, "plugin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageRoot, "words.tsv"), []byte("alpha\t/ˈælfə/\t第一个\nbeta\t第二个\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	fallback := &pluginsRemoveRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	pluginsRegister(c, &Deps{Rust: fallback})
	params := `{"state_root":"` + stateRoot + `","action":{"operation":"authoring_load","kind":"wordbook","id":"synthetic"}}`
	raw, err := c.Call(context.Background(), "plugins", []byte(params))
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Kind  string                       `json:"kind"`
			Words []map[string]json.RawMessage `json:"words"`
		} `json:"value"`
	}
	decodeErr := json.Unmarshal(raw, &envelope)
	var word string
	var phonetic json.RawMessage
	wordOK := false
	phoneticOK := false
	if decodeErr == nil && len(envelope.Value.Words) == 2 {
		wordOK = json.Unmarshal(envelope.Value.Words[0]["word"], &word) == nil && word == "alpha"
		wordOK = wordOK && json.Unmarshal(envelope.Value.Words[1]["word"], &word) == nil && word == "beta"
		phonetic, phoneticOK = envelope.Value.Words[1]["phonetic"]
	}
	if err != nil || decodeErr != nil || !envelope.OK || envelope.Value.Kind != "wordbook" || !wordOK || !phoneticOK || string(phonetic) != "null" {
		t.Fatalf("response=%s err=%v", raw, err)
	}
	if fallback.called {
		t.Fatal("wordbook authoring load called Rust")
	}
}

func TestPluginsAuthoringLoadFourKindsUseGo(t *testing.T) {
	for _, kind := range []plugins.Kind{plugins.PhraseTable, plugins.CommandTable, plugins.SymbolSet, plugins.Wordbook} {
		t.Run(string(kind), func(t *testing.T) {
			state := communityPluginFixture(t, kind)
			raw := pluginsAuthoringLoadCall(state, string(kind), "synthetic")
			var answer struct {
				OK    bool           `json:"ok"`
				Value map[string]any `json:"value"`
			}
			if json.Unmarshal(raw, &answer) != nil || !answer.OK || answer.Value["kind"] != string(kind) {
				t.Fatalf("response=%s", raw)
			}
			for _, key := range []string{"author", "description"} {
				if _, ok := answer.Value[key]; !ok {
					t.Fatalf("missing %s: %s", key, raw)
				}
			}
			if _, ok := answer.Value["builtin"]; ok {
				t.Fatalf("summary leaked into editor: %s", raw)
			}
		})
	}
}

func TestPluginsAuthoringLoadDiagnostics(t *testing.T) {
	for _, tc := range []struct{ kind, id, detail string }{
		{"effect", "synthetic", "这种插件不能在设置页编辑"},
		{"phrase_table", "latex-symbols", "随输入法分发的插件不能编辑"},
		{"wordbook", "../outside", "插件 id 无效"},
		{"wordbook", "missing", "插件文件夹不存在"},
	} {
		raw := pluginsAuthoringLoadCall(t.TempDir(), tc.kind, tc.id)
		expected := Err("plugin_not_editable", map[string]string{"detail": tc.detail})
		if string(raw) != string(expected) {
			t.Fatalf("%s/%s: %s", tc.kind, tc.id, raw)
		}
	}
}

func TestPluginsAuthoringLoadScriptManifestUsesGoDiagnostics(t *testing.T) {
	state := communityPluginFixture(t, plugins.Wordbook)
	root := filepath.Join(state, "plugins", "wordbook", "synthetic")
	for i, tc := range []struct{ manifest, detail string }{
		{"schema_version=2\nkind=\"script\"\n", "id 必须是字符串"},
		{syntheticScriptManifest, "plugin.toml 里的 kind 与所在目录不一致"},
	} {
		if i == 1 {
			if err := os.Remove(filepath.Join(root, "words.tsv")); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "main.wasm"), []byte{1}, 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(root, "plugin.toml"), []byte(tc.manifest), 0600); err != nil {
			t.Fatal(err)
		}
		fallback := &pluginsRemoveRustRecorder{}
		c := wire.New(wire.Options{})
		pluginsRegister(c, &Deps{Rust: fallback})
		params, err := json.Marshal(map[string]any{"state_root": state, "action": map[string]string{"operation": "authoring_load", "kind": "wordbook", "id": "synthetic"}})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := c.Call(context.Background(), "plugins", params)
		c.Close()
		detail := tc.detail
		if !plugins.Script.Supported() {
			detail = "不支持这个 schema_version"
		}
		expected := Err("plugin_not_editable", map[string]string{"detail": detail})
		if err != nil || string(raw) != string(expected) || fallback.called {
			t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called)
		}
	}
}
