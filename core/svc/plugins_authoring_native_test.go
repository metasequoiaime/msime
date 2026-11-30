//go:build bridge

package svc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"msime/core/plugins"
)

func nativePluginResponses(t *testing.T, requests []map[string]any) []any {
	t.Helper()
	library := os.Getenv("MSIME_PLUGIN_RUST_LIBRARY")
	if library == "" {
		t.Fatal("MSIME_PLUGIN_RUST_LIBRARY must name the built Rust Host API library")
	}
	const script = `import ctypes,json,sys
lib=ctypes.CDLL(sys.argv[1])
lib.msime_client_plugins.argtypes=[ctypes.c_char_p,ctypes.c_size_t]
lib.msime_client_plugins.restype=ctypes.c_void_p
lib.msime_client_string_free.argtypes=[ctypes.c_void_p]
results=[]
for request in json.load(sys.stdin):
 data=json.dumps(request).encode()
 answer=lib.msime_client_plugins(data,len(data))
 if not answer: raise RuntimeError("native response missing")
 try: results.append(json.loads(ctypes.string_at(answer)))
 finally: lib.msime_client_string_free(answer)
print(json.dumps(results))
`
	input, err := json.Marshal(requests)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "python3", "-c", script, library)
	command.Stdin = bytes.NewReader(input)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("native editor oracle failed: %s (%v)", output, err)
	}
	var results []any
	if err := json.Unmarshal(output, &results); err != nil || len(results) != len(requests) {
		t.Fatalf("invalid native result: %v", err)
	}
	return results
}

func TestPluginsAuthoringLoadMatchesRustHostAPI(t *testing.T) {
	requests := make([]map[string]any, 0)
	actual := make([]any, 0)
	names := make([]string, 0)
	add := func(name, state, kind, id string) {
		t.Helper()
		raw := pluginsAuthoringLoadCall(state, kind, id)
		var result any
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
		actual = append(actual, result)
		requests = append(requests, map[string]any{"state_root": state, "action": map[string]any{"operation": "authoring_load", "kind": kind, "id": id}})
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []plugins.Kind{plugins.PhraseTable, plugins.CommandTable, plugins.SymbolSet, plugins.Wordbook} {
		state := communityPluginFixture(t, kind)
		add(string(kind), state, string(kind), "synthetic")
		add(string(kind)+" unsafe", state, string(kind), "../outside")
		add(string(kind)+" absent", state, string(kind), "missing")
		write(filepath.Join(state, "plugins", string(kind), "file"), []byte("synthetic"))
		add(string(kind)+" file", state, string(kind), "file")
		pack := filepath.Join(state, "plugins", string(kind), "synthetic")
		write(filepath.Join(pack, "LICENSE.txt"), []byte{0xff, 0xfe, 0x00})
		add(string(kind)+" binary notice", state, string(kind), "synthetic")
		if err := os.Chmod(filepath.Join(pack, "LICENSE.txt"), 0); err != nil {
			t.Fatal(err)
		}
		add(string(kind)+" unreadable notice", state, string(kind), "synthetic")
	}
	for _, kind := range []string{"sound", "music", "effect", "helpcode", "script", "unknown"} {
		add(kind, t.TempDir(), kind, "synthetic")
	}
	add("official", t.TempDir(), "phrase_table", "latex-symbols")
	for _, mode := range []os.FileMode{0100, 0400, 0000} {
		state := communityPluginFixture(t, plugins.Wordbook)
		pack := filepath.Join(state, "plugins", "wordbook", "synthetic")
		if err := os.Chmod(pack, mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(pack, 0700) })
		add("restricted directory "+mode.String(), state, "wordbook", "synthetic")
	}
	mutations := []struct {
		name string
		edit func(string, string)
	}{
		{"no manifest", func(_, pack string) { _ = os.Remove(filepath.Join(pack, "plugin.toml")) }},
		{"invalid manifest", func(_, pack string) { write(filepath.Join(pack, "plugin.toml"), []byte("invalid")) }},
		{"non UTF8 manifest", func(_, pack string) { write(filepath.Join(pack, "plugin.toml"), []byte{0xff}) }},
		{"large manifest", func(_, pack string) {
			write(filepath.Join(pack, "plugin.toml"), bytes.Repeat([]byte("x"), plugins.MaxManifestBytes+1))
		}},
		{"missing words", func(_, pack string) { _ = os.Remove(filepath.Join(pack, "words.tsv")) }},
		{"empty words", func(_, pack string) { write(filepath.Join(pack, "words.tsv"), nil) }},
		{"bad words", func(_, pack string) { write(filepath.Join(pack, "words.tsv"), []byte("invalid")) }},
		{"wrong id before words", func(_, pack string) {
			path := filepath.Join(pack, "plugin.toml")
			data, _ := os.ReadFile(path)
			write(path, []byte(strings.Replace(string(data), `id="synthetic"`, `id="another"`, 1)))
			write(filepath.Join(pack, "words.tsv"), []byte("invalid"))
		}},
		{"unused file", func(_, pack string) { write(filepath.Join(pack, "unused.bin"), []byte("synthetic")) }},
		{"large notice", func(_, pack string) { write(filepath.Join(pack, "LICENSE.txt"), bytes.Repeat([]byte("x"), 65537)) }},
		{"invalid filename", func(_, pack string) { write(filepath.Join(pack, "bad name.txt"), []byte("synthetic")) }},
		{"subdirectory", func(_, pack string) {
			if err := os.Mkdir(filepath.Join(pack, "child"), 0700); err != nil {
				t.Fatal(err)
			}
		}},
		{"linked words", func(_, pack string) {
			_ = os.Remove(filepath.Join(pack, "words.tsv"))
			if err := os.Symlink(filepath.Join(t.TempDir(), "absent"), filepath.Join(pack, "words.tsv")); err != nil {
				t.Fatal(err)
			}
		}},
		{"linked package", func(_, pack string) {
			if err := os.Rename(pack, pack+"-moved"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(pack+"-moved", pack); err != nil {
				t.Fatal(err)
			}
		}},
		{"linked parent", func(state, _ string) {
			parent := filepath.Join(state, "plugins", "wordbook")
			if err := os.Rename(parent, parent+"-moved"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(parent+"-moved", parent); err != nil {
				t.Fatal(err)
			}
		}},
		{"hidden directory", func(_, pack string) {
			if err := os.Mkdir(filepath.Join(pack, ".hidden"), 0700); err != nil {
				t.Fatal(err)
			}
		}},
		{"file package", func(_, pack string) {
			if err := os.RemoveAll(pack); err != nil {
				t.Fatal(err)
			}
			write(pack, []byte("synthetic"))
		}},
	}
	for _, mutation := range mutations {
		state := communityPluginFixture(t, plugins.Wordbook)
		mutation.edit(state, filepath.Join(state, "plugins", "wordbook", "synthetic"))
		add(mutation.name, state, "wordbook", "synthetic")
	}
	state := communityPluginFixture(t, plugins.Wordbook)
	wordbookPath := filepath.Join(state, "plugins", "wordbook")
	write(filepath.Join(wordbookPath, "synthetic", "words.tsv"), []byte("invalid"))
	if err := os.Rename(wordbookPath, filepath.Join(state, "plugins", "phrase_table")); err != nil {
		t.Fatal(err)
	}
	add("wrong kind before words", state, "phrase_table", "synthetic")
	if plugins.Script.Supported() {
		for _, complete := range []bool{false, true} {
			state := communityPluginFixture(t, plugins.Wordbook)
			pack := filepath.Join(state, "plugins", "wordbook", "synthetic")
			if err := os.Remove(filepath.Join(pack, "words.tsv")); err != nil {
				t.Fatal(err)
			}
			manifest := "schema_version=2\nkind=\"script\"\n"
			if complete {
				manifest = syntheticScriptManifest
			}
			write(filepath.Join(pack, "plugin.toml"), []byte(manifest))
			write(filepath.Join(pack, "main.wasm"), []byte{1})
			add("script declaration complete="+fmt.Sprint(complete), state, "wordbook", "synthetic")
		}
	}
	expected := nativePluginResponses(t, requests)
	for i, result := range actual {
		if !reflect.DeepEqual(result, expected[i]) {
			t.Errorf("%s\nGo: %#v\nRust: %#v", names[i], result, expected[i])
		}
	}
	t.Logf("%d 个编辑器读取完整应答与 Rust 对照", len(actual))
}
