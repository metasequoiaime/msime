//go:build bridge

package svc

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"msime/core/plugins"
)

func TestPluginsCatalogExtraFieldsMatchesRustHostAPI(t *testing.T) {
	request := map[string]any{"state_root": t.TempDir(), "action": map[string]any{"operation": "catalog", "extra": true}}
	rust := &pluginsRemoveRustRecorder{}
	raw := pluginCatalogCall(t, request, rust)
	var actual any
	if rust.called || json.Unmarshal(raw, &actual) != nil {
		t.Fatalf("unexpected catalog response: %s", raw)
	}
	expected := nativePluginResponses(t, []map[string]any{request})
	if !reflect.DeepEqual(actual, expected[0]) {
		t.Fatalf("Go: %#v\nRust: %#v", actual, expected[0])
	}
}

func TestPluginsCatalogMatchesRustHostAPI(t *testing.T) {
	var requests []map[string]any
	var actual []any
	var names []string
	add := func(name, state, sounds, official string, scripts bool) {
		t.Helper()
		request := map[string]any{"state_root": state, "script_page": scripts, "action": map[string]string{"operation": "catalog"}}
		if sounds != "" {
			request["sound_packs"] = sounds
		}
		if official != "" {
			request["plugin_packs"] = official
		}
		rust := &pluginsRemoveRustRecorder{}
		response := pluginCatalogCall(t, request, rust)
		if rust.called {
			t.Fatalf("%s unexpectedly fell back to Rust", name)
		}
		var value any
		if err := json.Unmarshal(response, &value); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
		actual = append(actual, value)
		requests = append(requests, request)
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	mkdir := func(path string) {
		t.Helper()
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	add("empty", t.TempDir(), "", "", false)
	combined := t.TempDir()
	for _, kind := range []plugins.Kind{plugins.Sound, plugins.Music, plugins.CommandTable, plugins.Effect, plugins.PhraseTable, plugins.Helpcode, plugins.Wordbook, plugins.SymbolSet} {
		state := communityPluginFixture(t, kind)
		add(string(kind), state, "", "", false)
		state = communityPluginFixture(t, kind)
		mkdir(filepath.Join(combined, "plugins"))
		if err := os.Rename(filepath.Join(state, "plugins", string(kind)), filepath.Join(combined, "plugins", string(kind))); err != nil {
			t.Fatal(err)
		}
	}
	add("combined enum ordering", combined, "", "", true)
	add("missing lexical ancestor", combined+"/absent/..", "", "", false)
	for _, kind := range []plugins.Kind{plugins.Sound, plugins.PhraseTable, plugins.Helpcode, plugins.Wordbook} {
		for _, mutation := range []string{"missing manifest", "bad data", "wrong id", "unused", "notice", "child", "file package", "bad id", "unknown kind", "schema 2", "schema 3"} {
			state := communityPluginFixture(t, kind)
			pack := filepath.Join(state, "plugins", string(kind), "synthetic")
			manifestPath := filepath.Join(pack, "plugin.toml")
			data, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			switch mutation {
			case "missing manifest":
				if err := os.Remove(manifestPath); err != nil {
					t.Fatal(err)
				}
			case "bad data":
				if kind == plugins.Wordbook {
					write(filepath.Join(pack, "words.tsv"), []byte("invalid"))
				} else if kind == plugins.Helpcode {
					write(filepath.Join(pack, "table.txt"), []byte("invalid"))
				} else {
					write(manifestPath, []byte("invalid"))
				}
			case "wrong id":
				write(manifestPath, []byte(strings.Replace(string(data), `id="synthetic"`, `id="another"`, 1)))
				if kind == plugins.Wordbook {
					write(filepath.Join(pack, "words.tsv"), []byte("invalid"))
				}
			case "unused":
				write(filepath.Join(pack, "unused.bin"), []byte("synthetic"))
			case "notice":
				write(filepath.Join(pack, "LICENSE.txt"), []byte{0xff, 0x00})
				if err := os.Chmod(filepath.Join(pack, "LICENSE.txt"), 0); err != nil {
					t.Fatal(err)
				}
			case "child":
				mkdir(filepath.Join(pack, "child"))
			case "file package":
				if err := os.Rename(pack, pack+"-old"); err != nil {
					t.Fatal(err)
				}
				write(pack, []byte("synthetic"))
			case "bad id":
				if err := os.Rename(pack, filepath.Join(filepath.Dir(pack), "invalid name")); err != nil {
					t.Fatal(err)
				}
			case "unknown kind":
				write(manifestPath, []byte(strings.Replace(string(data), fmt.Sprintf("kind=%q", kind), `kind="unknown"`, 1)))
			case "schema 2", "schema 3":
				write(manifestPath, []byte(strings.Replace(string(data), "schema_version=1", "schema_version="+mutation[len(mutation)-1:], 1)))
			}
			add(string(kind)+" "+mutation, state, "", "", false)
		}
	}
	for _, mutation := range []string{"kind file", "kind link", "root link", "invalid UTF8", "hidden", "script hidden"} {
		state := t.TempDir()
		root := filepath.Join(state, "plugins")
		mkdir(root)
		switch mutation {
		case "kind file":
			write(filepath.Join(root, "wordbook"), []byte("synthetic"))
		case "kind link":
			if err := os.Symlink(t.TempDir(), filepath.Join(root, "wordbook")); err != nil {
				t.Fatal(err)
			}
		case "root link":
			if err := os.Rename(root, root+"-moved"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(root+"-moved", root); err != nil {
				t.Fatal(err)
			}
		case "invalid UTF8":
			mkdir(filepath.Join(root, "effect", "invalid-\xff\xfe\xe2\x82"))
		case "hidden":
			mkdir(filepath.Join(root, "wordbook", ".staging-synthetic"))
		case "script hidden":
			mkdir(filepath.Join(root, "script", "synthetic"))
			write(filepath.Join(root, "script", "synthetic", "plugin.toml"), []byte("schema_version=2\nkind=\"script\"\n"))
		}
		add(mutation, state, "", "", false)
	}
	// 音效目录与官方目录布局不同；同时覆盖用户保留 id 和隐式同级目录。
	bundle := t.TempDir()
	sounds := filepath.Join(bundle, "sound-packs")
	official := filepath.Join(bundle, "plugin-packs")
	mkdir(sounds)
	mkdir(official)
	state := t.TempDir()
	for _, tc := range []struct {
		kind   plugins.Kind
		id     string
		parent string
	}{{plugins.Sound, "default", sounds}, {plugins.Music, "msime-music-lofi", sounds}, {plugins.PhraseTable, "latex-symbols", filepath.Join(official, "phrase_table")}} {
		fixture := communityPluginFixture(t, tc.kind)
		pack := filepath.Join(fixture, "plugins", string(tc.kind), "synthetic")
		data, err := os.ReadFile(filepath.Join(pack, "plugin.toml"))
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(pack, "plugin.toml"), []byte(strings.Replace(string(data), `id="synthetic"`, fmt.Sprintf("id=%q", tc.id), 1)))
		mkdir(tc.parent)
		if err := os.Rename(pack, filepath.Join(tc.parent, tc.id)); err != nil {
			t.Fatal(err)
		}
		mkdir(filepath.Join(state, "plugins", string(tc.kind), tc.id))
	}
	mkdir(filepath.Join(official, "effect", "synthetic"))
	add("builtin and reserved", state, sounds, official, false)
	add("implicit official sibling", state, sounds, "", false)
	// 根链接会使 Rust 提前返回，内置结果保持枚举顺序。
	linked := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(linked, "plugins")); err != nil {
		t.Fatal(err)
	}
	add("linked root with builtins", linked, sounds, official, false)
	scriptState := t.TempDir()
	scriptPath := filepath.Join(scriptState, "plugins", "script", "synthetic")
	mkdir(scriptPath)
	write(filepath.Join(scriptPath, "plugin.toml"), []byte("schema_version=1\nkind=\"script\"\n"))
	add("script schema 1", scriptState, "", "", true)
	if plugins.Script.Supported() {
		for _, tc := range []struct{ name, manifest string }{
			{"script schema 2 missing id", "schema_version=2\nkind=\"script\"\n"},
			{"script schema 2 unknown hook", strings.Replace(syntheticScriptManifest, "hooks=['commit']", "hooks=['unknown']", 1)},
		} {
			state := t.TempDir()
			path := filepath.Join(state, "plugins", "script", "synthetic")
			mkdir(path)
			write(filepath.Join(path, "plugin.toml"), []byte(tc.manifest))
			add(tc.name, state, "", "", true)
		}
	}
	searchState := communityPluginFixture(t, plugins.Wordbook)
	searchRoot := filepath.Join(searchState, "plugins")
	if err := os.Chmod(searchRoot, 0100); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(searchRoot, 0700) })
	add("search-only root", searchState, "", "", false)
	expected := nativePluginResponses(t, requests)
	for i, value := range actual {
		if !reflect.DeepEqual(value, expected[i]) {
			t.Errorf("%s\nGo: %#v\nRust: %#v", names[i], value, expected[i])
		}
	}
	t.Logf("%d 个插件目录完整应答与 Rust 对照", len(actual))
}
