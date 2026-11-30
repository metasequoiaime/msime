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

	"msime/core/base/serde"
	"msime/core/plugins"
)

func TestPluginsAuthoringSaveMatchesRustHostAPI(t *testing.T) {
	type comparison struct {
		name, goState, rustState, kind string
		result                         any
	}
	var cases []comparison
	var requests []map[string]any
	add := func(name string, pack map[string]any, replace bool, setup func(string)) {
		t.Helper()
		goState, rustState := t.TempDir(), t.TempDir()
		if setup != nil {
			setup(goState)
			setup(rustState)
		}
		response := authoredSave(t, goState, pack, replace)
		var result any
		if err := json.Unmarshal(response, &result); err != nil {
			t.Fatal(err)
		}
		cases = append(cases, comparison{name: name, goState: goState, rustState: rustState, kind: pack["kind"].(string), result: result})
		requests = append(requests, map[string]any{"state_root": rustState, "action": map[string]any{"operation": "authoring_save", "pack": pack, "replace": replace}})
	}
	for _, kind := range []string{"phrase_table", "command_table", "symbol_set", "wordbook"} {
		add(kind, authoredFixture(kind), false, nil)
		pack := authoredFixture(kind)
		pack["author"], pack["description"] = " \t\n", nil
		add(kind+" blank optional", pack, false, nil)
		for _, replace := range []bool{false, true} {
			kind := kind
			add(fmt.Sprintf("%s replace=%v", kind, replace), authoredFixture(kind), replace, func(state string) {
				path := filepath.Join(state, "plugins", kind, "synthetic")
				if err := os.MkdirAll(path, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(path, "LICENSE.txt"), []byte{0xff, 0x00, 0xfe}, 0600); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
	texts := []string{"合成", "", " ", "'", `"`, `\`, `single' and "double"`, `'"\`, `'''"""\`, `a''b""c`, `"""`, `'''`, "alpha\tbeta", "alpha\nbeta", "alpha\r\nbeta", "\x00\x01\b\f\x7f", strings.Repeat("😀", 99) + "x", strings.Repeat("😀", 100)}
	for c := rune(0); c < 128; c++ {
		texts = append(texts, "x"+string(c)+"y")
	}
	texts = append(texts, "\u0085", "\u2028", "\u2029", "\ufeff", "a\n\n", `x""y'`, `x'\y`, `x"""y'''\`)
	for i, value := range texts {
		for _, kind := range []string{"phrase_table", "command_table", "symbol_set", "wordbook"} {
			pack := authoredFixture(kind)
			switch kind {
			case "phrase_table":
				pack["phrases"] = []any{map[string]any{"key": "a", "text": value}}
			case "command_table":
				pack["commands"] = []any{map[string]any{"trigger": "a", "title": "合成", "template": value}}
			case "symbol_set":
				pack["groups"] = []any{map[string]any{"tab": "symbols", "title": "合成", "items": []string{value}}}
			case "wordbook":
				pack["words"] = []any{map[string]any{"word": "alpha", "gloss": value}}
			}
			add(fmt.Sprintf("%s text %d", kind, i), pack, false, nil)
		}
	}
	for _, edit := range []struct {
		name   string
		change func(map[string]any)
	}{
		{"shape", func(pack map[string]any) { pack["commands"] = []any{} }},
		{"absent content", func(pack map[string]any) { delete(pack, "phrases") }},
		{"empty content", func(pack map[string]any) { pack["phrases"] = []any{} }},
		{"invalid id", func(pack map[string]any) { pack["id"] = "../outside" }},
		{"reserved id", func(pack map[string]any) { pack["id"] = "latex-symbols" }},
		{"blank name", func(pack map[string]any) { pack["name"] = "" }},
		{"invalid license", func(pack map[string]any) { pack["license"] = "MIT/CC0" }},
		{"missing required", func(pack map[string]any) { delete(pack, "license") }},
		{"unknown field", func(pack map[string]any) { pack["unknown"] = 1 }},
	} {
		pack := authoredFixture("phrase_table")
		edit.change(pack)
		add(edit.name, pack, false, nil)
	}
	// 用超长名称隔离生成大小的门禁：恰好上限时先报名称，超过一字节时先报清单太大。
	base := authoredFixture("phrase_table")
	base["name"] = ""
	encoded, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	var model plugins.AuthoredPack
	if err := serde.Parse(encoded, &model); err != nil {
		t.Fatal(err)
	}
	files, err := plugins.RenderAuthored(&model, "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	for _, delta := range []int{-1, 0, 1} {
		for _, quoted := range []bool{false, true} {
			pack := authoredFixture("phrase_table")
			count := plugins.MaxManifestBytes - len(files[plugins.ManifestName]) + delta
			if quoted {
				pack["name"] = strings.Repeat(`"`, count-5) + "'"
			} else {
				pack["name"] = strings.Repeat("x", count)
			}
			add(fmt.Sprintf("manifest bound %d quoted=%v", delta, quoted), pack, false, nil)
		}
	}
	for _, word := range []map[string]any{
		{"word": "#alpha", "gloss": "合成"}, {"word": "alpha\tbeta", "gloss": "合成"}, {"word": "alpha", "phonetic": "a\rb", "gloss": "合成"}, {"word": "alpha", "phonetic": "", "gloss": "合成"},
	} {
		pack := authoredFixture("wordbook")
		pack["words"] = []any{word}
		add("TSV "+word["word"].(string), pack, false, nil)
	}
	for _, slot := range []string{"file", "link"} {
		add("stray "+slot, authoredFixture("phrase_table"), false, func(state string) {
			parent := filepath.Join(state, "plugins", "phrase_table")
			if err := os.MkdirAll(parent, 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(parent, "synthetic")
			if slot == "file" {
				if err := os.WriteFile(path, []byte("synthetic"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Symlink(filepath.Join(state, "outside"), path); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	for _, noticeCase := range []string{"ordinary", "large", "unreadable", "unreadable other", "subdirectory", "hidden", "linked", "bad name", "reserved name", "too many", "combined too many"} {
		add("notice "+noticeCase, authoredFixture("wordbook"), true, func(state string) {
			path := filepath.Join(state, "plugins", "wordbook", "synthetic")
			if err := os.MkdirAll(path, 0700); err != nil {
				t.Fatal(err)
			}
			write := func(name string, data []byte) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(path, name), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			write("LICENSE.txt", []byte{0xff, 0x00, 0xfe})
			write("plugin.toml", []byte("invalid old manifest"))
			switch noticeCase {
			case "ordinary":
				write("README.MD", []byte("synthetic notice"))
			case "large":
				write("large.md", bytes.Repeat([]byte("x"), 65537))
			case "unreadable", "unreadable other":
				name := "other.txt"
				if noticeCase == "unreadable other" {
					name = "other.bin"
				}
				write(name, []byte("synthetic"))
				if err := os.Chmod(filepath.Join(path, name), 0); err != nil {
					t.Fatal(err)
				}
			case "subdirectory":
				if err := os.Mkdir(filepath.Join(path, "child"), 0700); err != nil {
					t.Fatal(err)
				}
			case "hidden":
				if err := os.Mkdir(filepath.Join(path, ".hidden"), 0700); err != nil {
					t.Fatal(err)
				}
			case "linked":
				if err := os.Symlink(filepath.Join(state, "outside"), filepath.Join(path, "link")); err != nil {
					t.Fatal(err)
				}
			case "bad name":
				write("bad name.txt", []byte("synthetic"))
			case "reserved name":
				write("CON.txt", []byte("synthetic"))
			case "too many", "combined too many":
				count := 15
				if noticeCase == "combined too many" {
					count = 14
				}
				for i := 0; i < count; i++ {
					write(fmt.Sprintf("notice-%02d.md", i), []byte("synthetic"))
				}
			}
		})
	}
	for _, replace := range []bool{false, true} {
		add(fmt.Sprintf("unreadable old directory replace=%v", replace), authoredFixture("phrase_table"), replace, func(state string) {
			parent := filepath.Join(state, "plugins", "phrase_table")
			path := filepath.Join(parent, "synthetic")
			if err := os.MkdirAll(path, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				entries, _ := os.ReadDir(parent)
				for _, entry := range entries {
					_ = os.Chmod(filepath.Join(parent, entry.Name()), 0700)
				}
			})
		})
	}
	for _, location := range []string{"root link", "kind link", "read-only root"} {
		add(location, authoredFixture("wordbook"), true, func(state string) {
			root := filepath.Join(state, "plugins")
			outside := filepath.Join(state, "outside")
			if err := os.Mkdir(outside, 0700); err != nil {
				t.Fatal(err)
			}
			if location == "root link" {
				if err := os.Symlink(outside, root); err != nil {
					t.Fatal(err)
				}
				return
			}
			if err := os.Mkdir(root, 0700); err != nil {
				t.Fatal(err)
			}
			if location == "kind link" {
				if err := os.Symlink(outside, filepath.Join(root, "wordbook")); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(filepath.Join(root, pluginPacksLock), nil, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(root, 0500); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(root, 0700) })
			}
		})
	}
	expected := nativePluginResponses(t, requests)
	for i, tc := range cases {
		if !reflect.DeepEqual(tc.result, expected[i]) {
			t.Errorf("%s\nGo: %#v\nRust: %#v", tc.name, tc.result, expected[i])
		}
		if value, ok := tc.result.(map[string]any); ok && value["ok"] == true {
			goPath, rustPath := filepath.Join(tc.goState, "plugins", tc.kind, "synthetic"), filepath.Join(tc.rustState, "plugins", tc.kind, "synthetic")
			goEntries, err := os.ReadDir(goPath)
			if err != nil {
				t.Fatal(err)
			}
			rustEntries, err := os.ReadDir(rustPath)
			if err != nil {
				t.Fatal(err)
			}
			if len(goEntries) != len(rustEntries) {
				t.Errorf("%s file count differs", tc.name)
				continue
			}
			for _, entry := range goEntries {
				actual, err := os.ReadFile(filepath.Join(goPath, entry.Name()))
				if err != nil {
					t.Fatal(err)
				}
				wanted, err := os.ReadFile(filepath.Join(rustPath, entry.Name()))
				if err != nil || !bytes.Equal(actual, wanted) {
					t.Errorf("%s/%s bytes differ: Go=%q Rust=%q err=%v", tc.name, entry.Name(), actual, wanted, err)
				}
			}
		}
	}
	t.Logf("%d 个编辑器保存完整应答及成功落盘字节与 Rust 对照", len(cases))
}
