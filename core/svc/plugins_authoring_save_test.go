package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"msime/core/base/storage"
	"msime/core/wire"
)

func authoredFixture(kind string) map[string]any {
	pack := map[string]any{"kind": kind, "id": "synthetic", "name": "合成插件", "version": "1", "license": "MIT", "author": "合成作者", "description": "  合成说明  "}
	switch kind {
	case "phrase_table":
		pack["phrases"] = []any{map[string]any{"key": "a", "text": "带 \"引号\" 和 \\ 的合成地址"}}
	case "command_table":
		pack["commands"] = []any{map[string]any{"trigger": "date", "title": "合成", "template": "{date} {time} {weekday}"}}
	case "symbol_set":
		pack["groups"] = []any{map[string]any{"tab": "symbols", "title": "合成", "keywords": " ", "items": []string{"→", "😀", `single' and "double"`}}, map[string]any{"tab": "kaomoji", "title": "合成", "items": []string{"(^_^)"}}}
	case "wordbook":
		pack["words"] = []any{map[string]any{"word": "alpha", "phonetic": "/æ/", "gloss": "合成"}, map[string]any{"word": "beta", "phonetic": nil, "gloss": "第二个合成"}}
	}
	return pack
}

func authoredCall(t *testing.T, state string, action map[string]any) []byte {
	t.Helper()
	c := wire.New(wire.Options{})
	defer c.Close()
	pluginsRegister(c, &Deps{Rust: skinResourcesRustMustNotRun{}})
	data, err := json.Marshal(map[string]any{"state_root": state, "action": action})
	if err != nil {
		t.Fatal(err)
	}
	response, err := c.Call(context.Background(), "plugins", data)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func authoredSave(t *testing.T, state string, pack map[string]any, replace bool) []byte {
	t.Helper()
	return authoredCall(t, state, map[string]any{"operation": "authoring_save", "pack": pack, "replace": replace})
}

func authoredValue(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var answer struct {
		OK    bool           `json:"ok"`
		Value map[string]any `json:"value"`
	}
	if err := json.Unmarshal(data, &answer); err != nil || !answer.OK {
		t.Fatalf("unexpected response: %s (%v)", data, err)
	}
	return answer.Value
}

func TestPluginsAuthoringSaveRoundTripAndRefuse(t *testing.T) {
	for _, kind := range []string{"phrase_table", "command_table", "symbol_set", "wordbook"} {
		t.Run(kind, func(t *testing.T) {
			state, pack := t.TempDir(), authoredFixture(kind)
			value := authoredValue(t, authoredSave(t, state, pack, false))
			if value["id"] != "synthetic" || value["kind"] != kind {
				t.Fatalf("summary: %#v", value)
			}
			manifest := filepath.Join(state, "plugins", kind, "synthetic", "plugin.toml")
			before, err := os.ReadFile(manifest)
			if err != nil {
				t.Fatal(err)
			}
			if got := authoredSave(t, state, pack, false); string(got) != string(Err("plugin_exists", nil)) {
				t.Fatalf("existing: %s", got)
			}
			authoredValue(t, authoredSave(t, state, pack, true))
			after, err := os.ReadFile(manifest)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("repeat changed manifest: %s (%v)", after, err)
			}
			loaded := authoredValue(t, authoredCall(t, state, map[string]any{"operation": "authoring_load", "kind": kind, "id": "synthetic"}))
			if loaded["description"] != pack["description"] {
				t.Fatalf("optional text trimmed: %#v", loaded)
			}
			pack["name"] = ""
			if got := authoredSave(t, state, pack, true); !bytes.Contains(got, []byte("plugin_invalid")) {
				t.Fatalf("invalid content: %s", got)
			}
			after, err = os.ReadFile(manifest)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("invalid save changed installed package")
			}
		})
	}
}

func TestPluginsAuthoringSaveRejectsMalformedRequestsWithoutRust(t *testing.T) {
	for _, edit := range []func(map[string]any, map[string]any){
		func(action, _ map[string]any) { delete(action, "replace") },
		func(action, _ map[string]any) { action["replace"] = nil },
		func(action, _ map[string]any) { action["extra"] = 1 },
		func(_, pack map[string]any) { delete(pack, "name") },
		func(_, pack map[string]any) { pack["name"] = nil },
		func(_, pack map[string]any) { pack["kind"] = "effect" },
		func(_, pack map[string]any) { pack["extra"] = 1 },
		func(_, pack map[string]any) { pack["phrases"] = []any{map[string]any{"key": "a"}} },
		func(_, pack map[string]any) {
			pack["phrases"] = []any{map[string]any{"key": "a", "text": "合成", "extra": 1}}
		},
	} {
		state, pack := t.TempDir(), authoredFixture("phrase_table")
		action := map[string]any{"operation": "authoring_save", "pack": pack, "replace": false}
		edit(action, pack)
		if got := authoredCall(t, state, action); string(got) != string(Err("invalid", nil)) {
			t.Fatalf("malformed: %s", got)
		}
		if _, err := os.Stat(filepath.Join(state, "plugins")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("malformed request created plugin root: %v", err)
		}
	}
}

func TestPluginsAuthoringSaveShapeAndReservedBeforeStorage(t *testing.T) {
	for _, tc := range []struct {
		edit         func(map[string]any)
		code, detail string
	}{
		{func(pack map[string]any) { pack["words"] = []any{} }, "plugin_invalid", "phrase_table 只能带 phrases 这一项内容"},
		{func(pack map[string]any) { pack["phrases"] = nil }, "plugin_invalid", "phrase_table 只能带 phrases 这一项内容"},
		{func(pack map[string]any) { pack["id"] = "../outside" }, "plugin_invalid", "插件 id 无效"},
		{func(pack map[string]any) { pack["id"] = "latex-symbols" }, "plugin_reserved", ""},
	} {
		state, pack := t.TempDir(), authoredFixture("phrase_table")
		tc.edit(pack)
		var fields map[string]string
		if tc.detail != "" {
			fields = map[string]string{"detail": tc.detail}
		}
		if got := authoredSave(t, state, pack, false); string(got) != string(Err(tc.code, fields)) {
			t.Fatalf("preflight: %s", got)
		}
		if _, err := os.Stat(filepath.Join(state, "plugins")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("preflight created root: %v", err)
		}
	}
}

func TestPluginsAuthoringSaveRejectsRelativeOptionalRootsBeforeStorage(t *testing.T) {
	for _, field := range []string{"sound_packs", "plugin_packs", "user_data"} {
		state := t.TempDir()
		request := map[string]any{"state_root": state, field: "relative", "action": map[string]any{"operation": "authoring_save", "pack": authoredFixture("wordbook"), "replace": false}}
		data, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		c := wire.New(wire.Options{})
		pluginsRegister(c, &Deps{Rust: skinResourcesRustMustNotRun{}})
		response, err := c.Call(context.Background(), "plugins", data)
		c.Close()
		if err != nil || string(response) != string(Err("invalid", nil)) {
			t.Fatalf("%s: %s, %v", field, response, err)
		}
		if _, err := os.Stat(filepath.Join(state, "plugins")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("invalid optional root wrote files: %v", err)
		}
	}
}

func TestPluginsAuthoringSaveGeneratesDistinctIDsConcurrently(t *testing.T) {
	state := t.TempDir()
	const count = 12
	results := make(chan []byte, count)
	var group sync.WaitGroup
	for i := 0; i < count; i++ {
		group.Go(func() {
			pack := authoredFixture("wordbook")
			pack["id"] = nil
			results <- authoredSave(t, state, pack, false)
		})
	}
	group.Wait()
	close(results)
	seen := map[string]bool{}
	for response := range results {
		id := authoredValue(t, response)["id"].(string)
		if len(id) != 11 || !strings.HasPrefix(id, "my-") || seen[id] {
			t.Fatalf("invalid generated id: %s", id)
		}
		seen[id] = true
	}
	if len(seen) != count {
		t.Fatalf("installed %d packages", len(seen))
	}
}

func TestPluginsGenerateAuthoredIDSkipsEveryExistingEntry(t *testing.T) {
	rootPath := t.TempDir()
	if err := os.Mkdir(filepath.Join(rootPath, "wordbook"), 0700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		path := filepath.Join(rootPath, "wordbook", fmt.Sprintf("my-%08x", i))
		if i == 0 {
			if err := os.WriteFile(path, []byte("synthetic"), 0600); err != nil {
				t.Fatal(err)
			}
		} else {
			if err := os.Mkdir(path, 0700); err != nil {
				t.Fatal(err)
			}
		}
	}
	root, err := storage.OpenPrivateDirectory(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	attempts := byte(0)
	id, err := pluginsGenerateAuthoredID(root, "wordbook", func(data []byte) (int, error) { data[3] = attempts; attempts++; return len(data), nil })
	if err != nil || id != "my-00000002" || attempts != 3 {
		t.Fatalf("id=%s err=%v attempts=%d", id, err, attempts)
	}
	id, err = pluginsGenerateAuthoredID(root, "wordbook", func(data []byte) (int, error) { return len(data), nil })
	if err == nil || id != "" {
		t.Fatalf("collision limit: %s, %v", id, err)
	}
	if _, err := pluginsGenerateAuthoredID(root, "wordbook", func([]byte) (int, error) { return 0, errors.New("synthetic random failure") }); err == nil {
		t.Fatal("random failure ignored")
	}
}
