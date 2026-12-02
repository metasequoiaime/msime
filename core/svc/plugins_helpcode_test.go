package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/wire"
)

func TestPluginsImportHelpcodeTableUsesGoAndReplacesPack(t *testing.T) {
	stateRoot := t.TempDir()
	rust := &pluginsRemoveRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	pluginsRegister(c, &Deps{Rust: rust})
	request := func(fileName, table string) []byte {
		raw, err := json.Marshal(map[string]any{
			"state_root": stateRoot,
			"action": map[string]any{
				"operation": "import_helpcode_table",
				"file_name": fileName,
				"text":      table,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		answer, err := c.Call(context.Background(), "plugins", raw)
		if err != nil {
			t.Fatal(err)
		}
		return answer
	}
	first := request("Mine.TXT", "# name: 合成辅助码\n你=ab\n")
	if string(first) != `{"ok":true,"value":{"author":null,"builtin":false,"description":"从 Mine.TXT 导入","entries":1,"id":"custom-mine","kind":"helpcode","license":"NOASSERTION","name":"合成辅助码","preview":[{"character":"你","code":"ab"}],"table":"table.txt","version":"1"}}` {
		t.Fatalf("first import = %s", first)
	}
	path := filepath.Join(stateRoot, "plugins", "helpcode", "custom-mine", "table.txt")
	if data, err := os.ReadFile(path); err != nil || string(data) != "# name: 合成辅助码\n你=ab\n" {
		t.Fatalf("installed table = %q, err=%v", data, err)
	}
	second := request("Mine.TXT", "你=cd\n好=ef\n")
	if string(second) == string(first) || !containsJSON(second, `"entries":2`) {
		t.Fatalf("replacement = %s", second)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "你=cd\n好=ef\n" {
		t.Fatalf("replaced table = %q, err=%v", data, err)
	}
	if rust.called {
		t.Fatal("helpcode import called the Rust fallback")
	}
}

func TestPluginsImportHelpcodeTableRejectsInvalidTextBeforeStorage(t *testing.T) {
	stateRoot := t.TempDir()
	rust := &pluginsRemoveRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	pluginsRegister(c, &Deps{Rust: rust})
	request := `{"state_root":"` + stateRoot + `","action":{"operation":"import_helpcode_table","file_name":"bad.txt","text":"你=abc\n"}}`
	raw, err := c.Call(context.Background(), "plugins", []byte(request))
	if err != nil || string(raw) != `{"detail":"bad.txt 第 1 行的码必须是 1 到 2 个小写字母","error":"plugin_invalid","ok":false}` {
		t.Fatalf("invalid import = %s, err=%v", raw, err)
	}
	if rust.called {
		t.Fatal("invalid helpcode import called the Rust fallback")
	}
	if _, err := os.Stat(filepath.Join(stateRoot, "plugins")); !os.IsNotExist(err) {
		t.Fatalf("invalid import created storage: %v", err)
	}
}

func TestPluginsImportHelpcodeMalformedActionDoesNotUseRust(t *testing.T) {
	rust := &pluginsRemoveRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	pluginsRegister(c, &Deps{Rust: rust})
	raw, err := c.Call(context.Background(), "plugins", []byte(`{"state_root":"/synthetic","action":{"operation":"import_helpcode_table","file_name":1}}`))
	if err != nil || string(raw) != `{"error":"invalid","ok":false}` || rust.called {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, rust.called)
	}
}
