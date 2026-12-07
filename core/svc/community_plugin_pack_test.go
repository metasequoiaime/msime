package svc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/plugins"
	"msime/core/wire"
)

func communityPluginFixture(t *testing.T, kind plugins.Kind) string {
	t.Helper()
	state := t.TempDir()
	dir := filepath.Join(state, "plugins", string(kind), "synthetic")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	content := ""
	files := map[string][]byte{}
	switch kind {
	case plugins.CommandTable:
		content = "commands=[{trigger=\"date\",title=\"合成\",template=\"{date}\"}]"
	case plugins.Effect:
		content = "[effect]\nstyle=\"sparks\""
	case plugins.Sound:
		content = "[sounds]\ndefault=\"key.wav\""
		files["key.wav"] = []byte("RIFF0000WAVE")
	case plugins.Music:
		content = "[music]\ntracks=[\"one.ogg\"]"
		files["one.ogg"] = []byte("OggS00000000")
	case plugins.PhraseTable:
		content = "phrases=[{key=\"a\",text=\"合成\"}]"
	case plugins.Helpcode:
		content = "[helpcode]\ntable=\"table.txt\""
		files["table.txt"] = []byte("甲=a\n乙=bc\n")
	case plugins.Wordbook:
		content = "[wordbook]\nfile=\"words.tsv\""
		files["words.tsv"] = []byte("alpha\t合成\n")
	case plugins.SymbolSet:
		content = "groups=[{tab=\"symbols\",title=\"合成\",items=[\"😀\"]}]"
	default:
		t.Fatalf("missing fixture for %s", kind)
	}
	files["plugin.toml"] = []byte(fmt.Sprintf("schema_version=1\nkind=%q\nid=\"synthetic\"\nname=\"合成插件\"\nversion=\"1\"\nlicense=\"MIT\"\ndescription=\"合成简介\"\n%s", kind, content))
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return state
}

func communityPluginCall(t *testing.T, deps *Deps, directory, state string, action map[string]any) []byte {
	t.Helper()
	c := wire.New(wire.Options{})
	defer c.Close()
	rustRouteBoundariesRegister(c, deps)
	request := map[string]any{"directory": directory, "action": action}
	if state != "" {
		request["state_root"] = state
	}
	data, err := sjson.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	response, err := c.Call(context.Background(), "community", data)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func TestCommunityPluginPackPreviewDoesNotRequireNetwork(t *testing.T) {
	for _, kind := range []plugins.Kind{plugins.Effect, plugins.Sound, plugins.Music, plugins.PhraseTable, plugins.Helpcode, plugins.Wordbook, plugins.SymbolSet, plugins.CommandTable} {
		t.Run(string(kind), func(t *testing.T) {
			state := communityPluginFixture(t, kind)
			response := communityPluginCall(t, &Deps{Rust: skinResourcesRustMustNotRun{}}, t.TempDir(), state, map[string]any{"operation": "plugin_pack_preview", "kind": kind, "plugin_id": "synthetic"})
			var answer struct {
				OK    bool                `json:"ok"`
				Value plugins.PackPreview `json:"value"`
			}
			if json.Unmarshal(response, &answer) != nil || !answer.OK || answer.Value.SuggestedName != "合成插件" || answer.Value.SuggestedDescription != "合成简介" || answer.Value.Size == 0 || answer.Value.FileCount < 1 {
				t.Fatalf("local pack preview: %s", response)
			}
		})
	}
}

func TestCommunityPluginPublishChecksLocalPackageBeforeAccount(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	state := communityPluginFixture(t, plugins.Effect)
	action := map[string]any{"operation": "plugin_publish", "kind": "effect", "plugin_id": "synthetic", "id": "d0000000-0000-4000-8000-000000000001", "name": "合成发布", "description": ""}
	response := communityPluginCall(t, &Deps{Rust: skinResourcesRustMustNotRun{}, Network: network}, t.TempDir(), state, action)
	if string(response) != string(Err("community_unauthorized", nil)) {
		t.Fatalf("guest publish: %s", response)
	}
	path := filepath.Join(state, "plugins", "effect", "synthetic", "plugin.toml")
	if err := os.WriteFile(path, []byte("invalid TOML = ["), 0600); err != nil {
		t.Fatal(err)
	}
	response = communityPluginCall(t, &Deps{Rust: skinResourcesRustMustNotRun{}}, t.TempDir(), state, action)
	if string(response) != string(Err("plugin_invalid", map[string]string{"detail": "plugin.toml 不是有效的 TOML"})) {
		t.Fatalf("local validation lost its detail: %s", response)
	}
}

func TestCommunityPluginPackRequiresScriptEngineBeforeAccountEffects(t *testing.T) {
	if plugins.Script.Supported() {
		for _, operation := range []string{"plugin_pack_preview", "plugin_publish"} {
			rust := &pluginsRemoveRustRecorder{}
			directory := filepath.Join(t.TempDir(), "account")
			action := map[string]any{"operation": operation, "kind": "script", "plugin_id": "synthetic"}
			if operation == "plugin_publish" {
				action["id"] = "d0000000-0000-4000-8000-000000000001"
				action["name"] = "合成"
				action["description"] = ""
			}
			response := communityPluginCall(t, &Deps{Rust: rust}, directory, t.TempDir(), action)
			if rust.called || string(response) != `{"error":"engine_unavailable","ok":false}` {
				t.Fatalf("script validation boundary: %s", response)
			}
			if _, err := os.Stat(directory); !os.IsNotExist(err) {
				t.Fatalf("fallback changed account storage: %v", err)
			}
		}
	}

	response := communityPluginCall(t, &Deps{Rust: skinResourcesRustMustNotRun{}}, t.TempDir(), "", map[string]any{"operation": "plugin_pack_preview", "kind": "effect", "plugin_id": "synthetic"})
	if string(response) != string(Err("community_invalid", nil)) {
		t.Fatalf("missing plugin root: %s", response)
	}
}
