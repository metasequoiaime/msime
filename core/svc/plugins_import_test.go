package svc

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"msime/core/base/storage"
	"msime/core/plugins"
	"msime/core/plugins/symbols"
	"msime/core/vocabulary"
	"msime/core/wire"
)

func pluginImportSource(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	manifest := "schema_version=1\nkind=\"effect\"\nid=\"synthetic\"\nname=\"合成特效\"\nversion=\"1\"\nlicense=\"MIT\"\n[effect]\nstyle=\"sparks\"\n" + extra
	if err := os.WriteFile(filepath.Join(dir, "plugin.toml"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func callPluginImport(t *testing.T, state, source string, rust *pluginsRemoveRustRecorder) []byte {
	t.Helper()
	c := wire.New(wire.Options{})
	defer c.Close()
	pluginsRegister(c, &Deps{Rust: rust})
	request, err := json.Marshal(map[string]any{"state_root": state, "action": map[string]any{"operation": "import", "source": source}})
	if err != nil {
		t.Fatal(err)
	}
	response, err := c.Call(context.Background(), "plugins", request)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func TestPluginsImportScriptPageWithoutValidatorDoesNotUseRust(t *testing.T) {
	if !plugins.Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	source, _ := scriptImportSource(t)
	core := wire.New(wire.Options{})
	defer core.Close()
	rust := &pluginsRemoveRustRecorder{}
	pluginsRegister(core, &Deps{Rust: rust})
	request, err := json.Marshal(map[string]any{"state_root": t.TempDir(), "script_page": true, "action": map[string]string{"operation": "import", "source": source}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := core.Call(context.Background(), "plugins", request)
	if err != nil || string(raw) != `{"error":"engine_unavailable","ok":false}` || rust.called {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, rust.called)
	}
}

func TestPluginsImportRoutesDirectoryAndZipThroughGo(t *testing.T) {
	for _, archive := range []bool{false, true} {
		t.Run(map[bool]string{false: "directory", true: "zip"}[archive], func(t *testing.T) {
			source := pluginImportSource(t, "")
			original, err := os.ReadFile(filepath.Join(source, "plugin.toml"))
			if err != nil {
				t.Fatal(err)
			}
			if archive {
				var data bytes.Buffer
				writer := zip.NewWriter(&data)
				member, err := writer.Create("wrapper/plugin.toml")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := member.Write(original); err != nil {
					t.Fatal(err)
				}
				if err := writer.Close(); err != nil {
					t.Fatal(err)
				}
				source = filepath.Join(t.TempDir(), "pack.zip")
				if err := os.WriteFile(source, data.Bytes(), 0600); err != nil {
					t.Fatal(err)
				}
			}
			state := t.TempDir()
			rust := &pluginsRemoveRustRecorder{}
			response := callPluginImport(t, state, source, rust)
			if rust.called || !bytes.Contains(response, []byte(`"ok":true`)) || !bytes.Contains(response, []byte(`"colors":[]`)) || !bytes.Contains(response, []byte(`"duration_ms":null`)) {
				t.Fatalf("Go import: %s (Rust called %v)", response, rust.called)
			}
			installed, err := os.ReadFile(filepath.Join(state, "plugins", "effect", "synthetic", "plugin.toml"))
			if err != nil || !bytes.Equal(installed, original) {
				t.Fatalf("different installed bytes: %v", err)
			}
		})
	}
}

func TestPluginsImportMalformedActionDoesNotUseRust(t *testing.T) {
	fallback := &pluginsRemoveRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	pluginsRegister(c, &Deps{Rust: fallback})
	raw, err := c.Call(context.Background(), "plugins", []byte(`{"state_root":"/synthetic","action":{"operation":"import","source":1}}`))
	if err != nil || string(raw) != `{"error":"invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s err=%v fallback=%v", raw, err, fallback.called)
	}
}

func TestPluginsImportReplacesWholePackAndKeepsOldPackOnInvalidInput(t *testing.T) {
	state := t.TempDir()
	old := filepath.Join(state, "plugins", "effect", "synthetic")
	if err := os.MkdirAll(old, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "old.txt"), []byte("synthetic old"), 0600); err != nil {
		t.Fatal(err)
	}
	response := callPluginImport(t, state, pluginImportSource(t, "intensity=101"), &pluginsRemoveRustRecorder{})
	if !bytes.Contains(response, []byte(`"error":"plugin_invalid"`)) {
		t.Fatalf("invalid source accepted: %s", response)
	}
	if _, err := os.Stat(filepath.Join(old, "old.txt")); err != nil {
		t.Fatalf("invalid import changed old package: %v", err)
	}
	response = callPluginImport(t, state, pluginImportSource(t, "intensity=70"), &pluginsRemoveRustRecorder{})
	if !bytes.Contains(response, []byte(`"ok":true`)) {
		t.Fatalf("replacement failed: %s", response)
	}
	entries, err := os.ReadDir(old)
	if err != nil || len(entries) != 1 || entries[0].Name() != "plugin.toml" {
		t.Fatalf("replacement mixed packages: %v, %v", entries, err)
	}
}

func TestPluginsImportFallbackHasNoDurableEffects(t *testing.T) {
	source := pluginImportSource(t, "")
	file := filepath.Join(source, "plugin.toml")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte(`kind="effect"`), []byte(`kind="script"`), 1)
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	rust := &pluginsRemoveRustRecorder{}
	response := callPluginImport(t, state, source, rust)
	if rust.called || !bytes.Contains(response, []byte(`"error":"plugin_invalid"`)) {
		t.Fatalf("invalid script schema was not rejected in Go: %s", response)
	}
	if _, err := os.Stat(filepath.Join(state, "plugins")); !os.IsNotExist(err) {
		t.Fatalf("invalid schema wrote plugins root: %v", err)
	}
	if !plugins.Script.Supported() {
		return
	}
	data = bytes.Replace(data, []byte("schema_version=1"), []byte("schema_version=2"), 1)
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	response = callPluginImport(t, state, source, rust)
	if rust.called || !bytes.Contains(response, []byte("plugin.toml 里有未知的键 effect")) {
		t.Fatalf("invalid script content was not rejected in Go: %s", response)
	}
	if _, err := os.Stat(filepath.Join(state, "plugins")); !os.IsNotExist(err) {
		t.Fatalf("invalid content wrote plugins root: %v", err)
	}
	if err := os.WriteFile(file, []byte(syntheticScriptManifest), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "main.wasm"), []byte{1}, 0600); err != nil {
		t.Fatal(err)
	}
	response = callPluginImport(t, state, source, rust)
	if rust.called || string(response) != `{"error":"engine_unavailable","ok":false}` {
		t.Fatalf("native fallback was not removed: %s", response)
	}
	if _, err := os.Stat(filepath.Join(state, "plugins")); !os.IsNotExist(err) {
		t.Fatalf("fallback wrote plugins root: %v", err)
	}

}

func TestPluginsImportRestoresBackupWhenFinalRenameFails(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "effect", "synthetic"), 0700); err != nil {
		t.Fatal(err)
	}
	oldFile := filepath.Join(root, "effect", "synthetic", "old.txt")
	if err := os.WriteFile(oldFile, []byte("synthetic old"), 0600); err != nil {
		t.Fatal(err)
	}
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	kind, err := directory.OpenDirectory("effect")
	if err != nil {
		t.Fatal(err)
	}
	defer kind.Close()
	if err := pluginsReplaceStaging(directory, "missing-staging", kind, "synthetic"); err == nil {
		t.Fatal("missing staging directory was installed")
	}
	data, err := os.ReadFile(oldFile)
	if err != nil || string(data) != "synthetic old" {
		t.Fatalf("rollback lost old package: %q %v", data, err)
	}
	entries, err := kind.ReadNames()
	if err != nil || len(entries) != 1 || entries[0] != "synthetic" {
		t.Fatalf("rollback left backup: %v %v", entries, err)
	}
}

func TestPluginsImportSweepsOnlyOldRealLeftovers(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{".staging-old", ".staging-new", "effect/.replaced-old", "effect/.old-new", "effect/normal"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, "old") {
			old := time.Now().Add(-2 * time.Hour)
			if err := os.Chtimes(path, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	pluginsSweepLeftovers(directory, time.Now())
	for _, name := range []string{".staging-old", "effect/.replaced-old"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("old leftover remains: %s %v", name, err)
		}
	}
	for _, name := range []string{".staging-new", "effect/.old-new", "effect/normal"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatalf("active directory was swept: %s %v", name, err)
		}
	}
}

func TestPluginsConcurrentImportsPublishWholeSnapshot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "plugins")
	var workers sync.WaitGroup
	errors := make(chan error, 8)
	for i := 0; i < 8; i++ {
		source := pluginImportSource(t, "")
		name := "a.txt"
		if i%2 == 1 {
			name = "b.txt"
		}
		if err := os.WriteFile(filepath.Join(source, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		pack, err := plugins.ReadSource(source)
		if err != nil {
			t.Fatal(err)
		}
		workers.Add(1)
		go func() { defer workers.Done(); errors <- pluginsInstallPackage(root, pack) }()
	}
	workers.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, "effect", "synthetic"))
	if err != nil || len(entries) != 2 {
		t.Fatalf("concurrent imports mixed snapshots: %v %v", entries, err)
	}
	for _, path := range []string{root, filepath.Join(root, "effect")} {
		entries, err := os.ReadDir(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") {
				t.Fatalf("leftover after import: %s", entry.Name())
			}
		}
	}
}

func TestPluginsImportDoesNotFollowKindOrTargetSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 创建链接需要额外权限")
	}
	for _, kindLink := range []bool{true, false} {
		state, outside := t.TempDir(), t.TempDir()
		root := filepath.Join(state, "plugins")
		path := filepath.Join(root, "effect")
		if !kindLink {
			path = filepath.Join(path, "synthetic")
		}
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, path); err != nil {
			t.Fatal(err)
		}
		response := callPluginImport(t, state, pluginImportSource(t, ""), &pluginsRemoveRustRecorder{})
		if bytes.Contains(response, []byte(`"ok":true`)) == kindLink {
			t.Fatalf("wrong symlink policy (kind=%v): %s", kindLink, response)
		}
		entries, err := os.ReadDir(outside)
		if err != nil || len(entries) != 0 {
			t.Fatalf("import escaped plugin root: %v %v", entries, err)
		}
	}
}

func TestPluginsImportedDataPacksBecomeAvailableToReaders(t *testing.T) {
	for _, kind := range []string{"helpcode", "wordbook", "symbol_set"} {
		t.Run(kind, func(t *testing.T) {
			source, err := filepath.Abs(filepath.Join("..", "..", "crates", "client-services", "tests", "fixtures", "plugin-packs", "valid", kind+"-basic"))
			if err != nil {
				t.Fatal(err)
			}
			state := t.TempDir()
			rust := &pluginsRemoveRustRecorder{}
			response := callPluginImport(t, state, source, rust)
			var result struct {
				OK    bool `json:"ok"`
				Value struct {
					ID      string                  `json:"id"`
					Entries int                     `json:"entries"`
					Preview []plugins.HelpcodeEntry `json:"preview"`
				} `json:"value"`
			}
			if err := json.Unmarshal(response, &result); err != nil || !result.OK || rust.called {
				t.Fatalf("Go data import: %s %v", response, err)
			}
			root := filepath.Join(state, "plugins")
			switch kind {
			case "helpcode":
				if result.Value.Entries < 1 || len(result.Value.Preview) < 1 {
					t.Fatalf("helpcode summary: %s", response)
				}
			case "wordbook":
				book, ok := vocabulary.LoadPluginWordbook(root, "pack-"+result.Value.ID)
				if !ok || len(book.Entries) < 1 {
					t.Fatalf("imported wordbook not readable: %#v", book)
				}
			case "symbol_set":
				groups := symbols.List(root)
				if len(groups) < 1 || groups[0].Pack != result.Value.ID {
					t.Fatalf("imported groups not visible: %#v", groups)
				}
			}
		})
	}
}
