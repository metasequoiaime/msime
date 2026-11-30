//go:build bridge

package pluginruntime

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/plugins"
	msimeengine "msime/engine-go"
)

func TestStorageRealEngineClearingRefusesStaleBuffersAndFailuresRetry(t *testing.T) {
	session, root := nativeRuntimeSession(t)
	pluginRoot := filepath.Join(root, "plugins")
	if err := os.Mkdir(pluginRoot, 0700); err != nil {
		t.Fatal(err)
	}
	write, err := plugins.LockRootWrite(pluginRoot)
	if err != nil {
		t.Fatal(err)
	}
	grants := []byte(`{"format_version":1,"plugins":[{"id":"synthetic","hash":"` + strings.Repeat("a", 64) + `","enabled":true,"granted":["persist_data"]}]}`)
	if err := write.Directory.WriteFile(plugins.ScriptGrantsFile, grants); err != nil {
		t.Fatal(err)
	}
	if err := write.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := NewStorage(pluginRoot)
	if err != nil {
		t.Fatal(err)
	}
	if status, err := store.Write("synthetic", 0, []byte("seed")); err != nil || status != msimeengine.StorageSaved {
		t.Fatal(status, err)
	}
	module, err := os.ReadFile(filepath.Join("..", "..", "crates", "engine-capi", "go", "testdata", "storage.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	integers := make([]uint32, len(module))
	for i, value := range module {
		integers[i] = uint32(value)
	}
	pack, err := json.Marshal(map[string]any{"packs": []any{map[string]any{"id": "synthetic", "hash": strings.Repeat("a", 64), "module": integers, "declaration": map[string]any{"permissions": []string{"persist_data"}, "hooks": []string{"input"}, "memory_pages": 1}, "granted": []string{"persist_data"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.SetScripts(pack, store); err != nil {
		t.Fatal(err)
	}
	if _, err := session.SetMode(msimeengine.InputModeLifecycle, 0); err != nil {
		t.Fatal(err)
	}
	for _, field := range []msimeengine.Field{{Op: msimeengine.FocusTraits, Traits: msimeengine.TraitKnown}, {Op: msimeengine.FocusIn}} {
		if _, err := session.Focus(field); err != nil {
			t.Fatal(err)
		}
	}
	typeKey := func() {
		t.Helper()
		if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'n'}); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		typeKey()
		if err := session.Flush(); err != nil {
			t.Fatal(err)
		}
		data, epoch, err := store.Read("synthetic")
		if err != nil || epoch != 0 {
			t.Fatal(epoch, err)
		}
		if bytes.HasPrefix(data, []byte("seed")) && len(data) > 4 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("real Wasm did not write storage")
		}
		if _, err := session.Command(msimeengine.InputCommandCancel); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	write, err = plugins.LockRootWrite(pluginRoot)
	if err != nil {
		t.Fatal(err)
	}
	epoch, err := plugins.ClearScriptData(write.Directory, "synthetic", true)
	if closeErr := write.Close(); err != nil || closeErr != nil || epoch != 1 {
		t.Fatal(epoch, err, closeErr)
	}
	typeKey()
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	if data, epoch, err := store.Read("synthetic"); err != nil || len(data) != 0 || epoch != 1 {
		t.Fatal("stale callback revived cleared storage", len(data), epoch, err)
	}
	if err := session.SetScripts(pack, store); err != nil {
		t.Fatal(err)
	}
	typeKey()
	leaf := filepath.Join(pluginRoot, plugins.ScriptDataDirectory, "synthetic.bin")
	if err := os.Mkdir(leaf, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(leaf) })
	if err := session.Flush(); !errors.Is(err, msimeengine.StatusStorage) {
		t.Fatalf("I/O failure was not retryable: %v", err)
	}
	if err := os.Remove(leaf); err != nil {
		t.Fatal(err)
	}
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	data, epoch, err := store.Read("synthetic")
	if err != nil || epoch != 1 || !bytes.Equal(data, []byte("x")) {
		t.Fatalf("dirty storage was lost after retry: size=%d epoch=%d err=%v", len(data), epoch, err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
}
