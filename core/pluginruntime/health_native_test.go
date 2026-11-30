//go:build bridge

package pluginruntime

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/core/plugins"
	msimeengine "msime/engine-go"
)

func TestHealthPublisherRealEngineAdoptsAtSafePointsRetriesAndRecovers(t *testing.T) {
	session, root := nativeRuntimeSession(t)
	pluginRoot := filepath.Join(root, "plugins")
	packRoot := filepath.Join(pluginRoot, "script", "synthetic-health")
	if err := os.MkdirAll(packRoot, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := []byte("schema_version=2\nkind='script'\nid='synthetic-health'\nname='合成诊断'\nversion='1'\nlicense='MIT'\npermissions=[]\n[script]\nabi=1\nmodule='main.wasm'\nhooks=['input']\nmemory_pages=1\n")
	module, err := os.ReadFile(filepath.Join("..", "..", "crates", "engine-capi", "tests", "fixtures", "script-validation-trap-init.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	hash := plugins.ScriptContentHash(manifest, module, nil)
	for name, data := range map[string][]byte{plugins.ManifestName: manifest, "main.wasm": module} {
		if err := os.WriteFile(filepath.Join(packRoot, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeGrant := func(revision int) {
		t.Helper()
		writer, err := plugins.LockRootWrite(pluginRoot)
		if err != nil {
			t.Fatal(err)
		}
		defer writer.Close()
		raw, err := json.Marshal(map[string]any{"format_version": 1, "revision": revision, "plugins": []any{map[string]any{"id": "synthetic-health", "hash": hash, "enabled": true, "granted": []string{}}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := writer.Directory.WriteFile(plugins.ScriptGrantsFile, raw); err != nil {
			t.Fatal(err)
		}
	}
	writeGrant(7)
	loader, err := NewLoader(pluginRoot, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loader.Bind(session); err != nil {
		t.Fatal(err)
	}
	userData := filepath.Join(root, "user")
	publisher, err := NewHealthPublisher(userData)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(userData, plugins.ScriptHealthFile)
	old := []byte(`{"format_version":1,"plugins":[{"id":"old","hash":"old","disabled":"failed"}]}`)
	if err := os.WriteFile(path, old, 0600); err != nil {
		t.Fatal(err)
	}
	if err := publisher.Flush(session); err != nil {
		t.Fatal(err)
	}
	checkOld := func() {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(raw, old) {
			t.Fatal("inactive owner changed another process's records", err)
		}
	}
	checkOld()
	if _, err := session.SetMode(msimeengine.InputModeLifecycle, 0); err != nil {
		t.Fatal(err)
	}
	if err := publisher.Adopt(session); err != nil {
		t.Fatal(err)
	}
	checkOld()
	if err := publisher.Flush(session); err != nil {
		t.Fatal(err)
	}
	if records := plugins.ScriptHealthRecords(userData); len(records) != 0 {
		t.Fatal(records)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := publisher.Flush(session); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("unchanged health was replaced", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	for _, field := range []msimeengine.Field{{Op: msimeengine.FocusTraits, Traits: msimeengine.TraitKnown}, {Op: msimeengine.FocusIn}} {
		if _, err := session.Focus(field); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'n'}); err != nil {
			t.Fatal(err)
		}
		err := publisher.Flush(session)
		if errors.Is(err, msimeengine.StatusStorage) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("initialization failure never reached the writer")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := publisher.Flush(session); err != nil {
		t.Fatal(err)
	}
	if got := plugins.ScriptHealthRecords(userData); len(got) != 1 || got[0] != (plugins.ScriptHealth{ID: "synthetic-health", Hash: hash, Disabled: "init"}) {
		t.Fatal(got)
	}
	writeGrant(8)
	if _, err := loader.Bind(session); err != nil {
		t.Fatal(err)
	}
	if err := publisher.Flush(session); err != nil {
		t.Fatal(err)
	}
	if records := plugins.ScriptHealthRecords(userData); len(records) != 0 {
		t.Fatal("new successful grant revision did not clear diagnostics", records)
	}
	if err := publisher.Close(session); err != nil {
		t.Fatal(err)
	}
	if err := publisher.Close(session); err != nil {
		t.Fatal("repeated publisher close", err)
	}

}
