package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/plugins"
	"msime/core/router"
	"msime/core/wire"
)

type pluginsRemoveRustRecorder struct{ called bool }

func (r *pluginsRemoveRustRecorder) Call(context.Context, string, []byte) ([]byte, error) {
	r.called = true
	return []byte(`{"ok":true,"value":{"owner":"rust"}}`), nil
}

func pluginsRemoveRequest(t *testing.T, stateRoot, kind, id string) []byte {
	t.Helper()
	request, err := json.Marshal(map[string]any{
		"state_root": stateRoot,
		"action": map[string]any{
			"operation": "remove",
			"kind":      kind,
			"id":        id,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func TestPluginsRemoveDataPackAndMissingScriptUseGo(t *testing.T) {
	stateRoot := t.TempDir()
	pack := filepath.Join(stateRoot, "plugins", "symbol_set", "synthetic")
	if err := os.MkdirAll(pack, 0o700); err != nil {
		t.Fatal(err)
	}
	rust := &pluginsRemoveRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	pluginsRegister(c, &Deps{Rust: rust})

	removed, err := c.Call(context.Background(), "plugins", pluginsRemoveRequest(t, stateRoot, "symbol_set", "synthetic"))
	if err != nil || string(removed) != `{"ok":true,"value":null}` {
		t.Fatalf("Go remove = %s, err=%v", removed, err)
	}
	if _, err := os.Stat(pack); !os.IsNotExist(err) {
		t.Fatalf("removed pack still exists: %v", err)
	}
	if rust.called {
		t.Fatal("data plugin remove called the Rust fallback")
	}

	script, err := c.Call(context.Background(), "plugins", pluginsRemoveRequest(t, stateRoot, "script", "synthetic"))
	want := `{"ok":true,"value":null}`
	if !plugins.Script.Supported() {
		want = `{"error":"invalid","ok":false}`
	}
	if err != nil || string(script) != want || rust.called {
		t.Fatalf("script remove = %s, err=%v rust=%v", script, err, rust.called)
	}
	unknown, err := c.Call(context.Background(), "plugins", pluginsRemoveRequest(t, stateRoot, "future-kind", "synthetic"))
	if err != nil || string(unknown) != `{"error":"invalid","ok":false}` || rust.called {
		t.Fatalf("unknown kind = %s, err=%v rust=%v", unknown, err, rust.called)
	}
}

func TestPluginsRemoveRejectsReservedSoundPackInGo(t *testing.T) {
	rust := &pluginsRemoveRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	pluginsRegister(c, &Deps{Rust: rust})
	stateRoot := t.TempDir()
	raw, err := c.Call(context.Background(), "plugins", pluginsRemoveRequest(t, stateRoot, "sound", "default"))
	if err != nil || string(raw) != `{"error":"plugin_reserved","ok":false}` {
		t.Fatalf("reserved sound pack = %s, err=%v", raw, err)
	}
	if rust.called {
		t.Fatal("reserved sound pack called the Rust fallback")
	}
}

func TestPluginsRemoveRejectsInvalidIDInGo(t *testing.T) {
	rust := &pluginsRemoveRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	pluginsRegister(c, &Deps{Rust: rust})
	raw, err := c.Call(context.Background(), "plugins", pluginsRemoveRequest(t, t.TempDir(), "symbol_set", "../outside"))
	if err != nil || string(raw) != `{"detail":"插件 id 无效","error":"plugin_invalid","ok":false}` {
		t.Fatalf("invalid plugin id = %s, err=%v", raw, err)
	}
	if rust.called {
		t.Fatal("invalid plugin id called the Rust fallback")
	}
}

var _ router.Caller = (*pluginsRemoveRustRecorder)(nil)
