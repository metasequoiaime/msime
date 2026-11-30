//go:build bridge

package pluginruntime

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/core/plugins"
	msimeengine "msime/engine-go"
)

func TestLoaderRealEngineWaitsForApprovedBytesAndReloadsWithoutPoisoningCache(t *testing.T) {
	session, root := nativeRuntimeSession(t)
	pluginRoot := filepath.Join(root, "plugins")
	packRoot := filepath.Join(pluginRoot, "script", "synthetic")
	if err := os.MkdirAll(packRoot, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := []byte("schema_version=2\nkind='script'\nid='synthetic'\nname='合成运行时加载'\nversion='1'\nlicense='MIT'\npermissions=['persist_data']\n[script]\nabi=1\nmodule='main.wasm'\nhooks=['input']\nmemory_pages=1\ndata=['b.bin','a.bin']\n[[script.settings]]\nkey='flag'\ntitle='开关'\ntype='bool'\ndefault=true\n")
	module, err := os.ReadFile(filepath.Join("..", "..", "crates", "engine-capi", "go", "testdata", "storage.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	dataFiles := [][]byte{[]byte("synthetic-b"), []byte("synthetic-a")}
	hash := plugins.ScriptContentHash(manifest, module, dataFiles)
	for name, contents := range map[string][]byte{plugins.ManifestName: manifest, "main.wasm": []byte("synthetic-unapproved-module"), "b.bin": dataFiles[0], "a.bin": dataFiles[1]} {
		if err := os.WriteFile(filepath.Join(packRoot, name), contents, 0600); err != nil {
			t.Fatal(err)
		}
	}
	grant := map[string]any{"id": "synthetic", "hash": hash, "enabled": true, "granted": []string{"persist_data"}}
	writeGrant := func(revision uint64) {
		t.Helper()
		write, err := plugins.LockRootWrite(pluginRoot)
		if err != nil {
			t.Fatal(err)
		}
		defer write.Close()
		raw, err := json.Marshal(map[string]any{"format_version": 1, "revision": revision, "plugins": []any{grant}})
		if err != nil {
			t.Fatal(err)
		}
		if err := write.Directory.WriteFile(plugins.ScriptGrantsFile, raw); err != nil {
			t.Fatal(err)
		}
	}
	writeGrant(7)
	loader, err := NewLoader(pluginRoot, "")
	if err != nil {
		t.Fatal(err)
	}
	if status, err := loader.storage.Write("synthetic", 0, []byte("seed")); err != nil || status != msimeengine.StorageSaved {
		t.Fatal(status, err)
	}
	plan, err := loader.Bind(session)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Document.Packs) != 1 || !plan.Document.Packs[0].Pending || len(plan.Document.Packs[0].Module) != 0 {
		t.Fatalf("unapproved bytes escaped the loader: %#v", plan)
	}
	if _, err := session.SetMode(msimeengine.InputModeLifecycle, 0); err != nil {
		t.Fatal(err)
	}
	for _, field := range []msimeengine.Field{{Op: msimeengine.FocusTraits, Traits: msimeengine.TraitKnown}, {Op: msimeengine.FocusIn}} {
		if _, err := session.Focus(field); err != nil {
			t.Fatal(err)
		}
	}
	tick := func() {
		t.Helper()
		if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'n'}); err != nil {
			t.Fatal(err)
		}
		if err := session.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	if data, _, err := loader.storage.Read("synthetic"); err != nil || string(data) != "seed" {
		t.Fatal("waiting plan executed unapproved bytes", err)
	}
	if err := os.WriteFile(filepath.Join(packRoot, "main.wasm"), module, 0600); err != nil {
		t.Fatal(err)
	}
	plan, err = loader.Bind(session)
	if err != nil || plan.Document.Packs[0].Pending {
		t.Fatal("approved module did not become ready", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		tick()
		data, _, err := loader.storage.Read("synthetic")
		if err != nil {
			t.Fatal(err)
		}
		if bytes.HasPrefix(data, []byte("seed")) && len(data) > 4 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("waiting entry poisoned the approved module cache")
		}
		if _, err := session.Command(msimeengine.InputCommandCancel); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	before, _, _ := loader.storage.Read("synthetic")
	if err := os.WriteFile(filepath.Join(packRoot, "main.wasm"), []byte("synthetic-changed-again"), 0600); err != nil {
		t.Fatal(err)
	}
	plan, err = loader.Bind(session)
	if err != nil || !plan.Document.Packs[0].Pending {
		t.Fatal("changed module was not left waiting", err)
	}
	tick()
	after, _, err := loader.storage.Read("synthetic")
	if err != nil || len(after) != len(before)+1 || !bytes.HasPrefix(after, before) {
		t.Fatal("waiting entry lost the existing approved cache", len(before), len(after), err)
	}
	grant["enabled"] = false
	writeGrant(8)
	plan, err = loader.Bind(session)
	if err != nil || len(plan.Document.Packs) != 0 {
		t.Fatal("disabled grant remained attached", err)
	}
	tick()
	last, _, err := loader.storage.Read("synthetic")
	if err != nil || !bytes.Equal(last, after) {
		t.Fatal("disabled plugin still received input", err)
	}
}
