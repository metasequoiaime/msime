package svc

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"msime/core/plugins"
)

func scriptRemovalFixture(t *testing.T, id string) (string, string) {
	t.Helper()
	state := t.TempDir()
	root := scriptGrantFixture(t, state, id, "zz")
	writeGrantDocument(t, root, plugins.MaxScriptRevision-2, []any{scriptGrantRow(id, true, "read_commit", "persist_data"), scriptGrantRow("other", false, "read_commit")})
	settings := `{"format_version":1,"revision":7,"plugins":{"` + id + `":{"values":{"number":5},"storage_epoch":2},"other":{"values":{"number":6},"storage_epoch":4}}}`
	writeScriptTestFile(t, filepath.Join(root, plugins.ScriptSettingsFile), []byte(settings))
	writeScriptTestFile(t, filepath.Join(root, plugins.ScriptDataDirectory, id+".bin"), []byte("synthetic-storage"))
	return state, root
}

func callScriptRemoval(t *testing.T, state, kind, id string) []byte {
	t.Helper()
	rust := &pluginsRemoveRustRecorder{}
	raw := pluginCatalogCall(t, map[string]any{"state_root": state, "action": map[string]any{"operation": "remove", "kind": kind, "id": id}}, rust)
	if rust.called {
		t.Fatalf("remove called Rust: %s", raw)
	}
	return raw
}

func TestPluginsRemoveScriptRevokesBeforeRemovingPackAndInvalidatesStorage(t *testing.T) {
	state, root := scriptRemovalFixture(t, "synthetic")
	for expectedEpoch := uint64(3); expectedEpoch <= 4; expectedEpoch++ {
		raw := callScriptRemoval(t, state, "script", "synthetic")
		if string(raw) != `{"ok":true,"value":null}` {
			t.Fatalf("script removal: %s", raw)
		}
		grants := plugins.ReadScriptGrants(root)
		if grants.Revision != plugins.MaxScriptRevision-1 || len(grants.Plugins) != 1 || grants.Plugins[0].ID != "other" {
			t.Fatalf("script authorization survived uninstall: %#v", grants)
		}
		settings := readScriptTestDocument(t, root)
		entry := settings["plugins"].(map[string]any)["synthetic"].(map[string]any)
		if entry["storage_epoch"] != expectedEpoch || len(entry["values"].(map[string]any)) != 0 || settings["plugins"].(map[string]any)["other"].(map[string]any)["storage_epoch"] != uint64(4) {
			t.Fatalf("uninstall did not clear values and retain epoch: %#v", settings)
		}
		for _, path := range []string{filepath.Join(root, "script", "synthetic"), filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin")} {
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatalf("uninstall left target %s: %v", filepath.Base(path), err)
			}
		}
	}
}

func TestPluginsRemoveOfficialScriptShadowKeepsBuiltinAuthorizationAndStorage(t *testing.T) {
	state, root := scriptRemovalFixture(t, "uuid")
	paths := []string{plugins.ScriptGrantsFile, plugins.ScriptSettingsFile, filepath.Join(plugins.ScriptDataDirectory, "uuid.bin")}
	before := map[string][]byte{}
	for _, path := range paths {
		data, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		before[path] = data
	}
	if raw := callScriptRemoval(t, state, "script", "uuid"); string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("official shadow removal: %s", raw)
	}
	for _, path := range paths {
		data, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || !bytes.Equal(data, before[path]) {
			t.Fatalf("official shadow removal changed builtin state: %s", path)
		}
	}
}

func TestPluginsRemoveScriptStorageFailureLeavesPackButAlreadyRevokesGrant(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("链接隔离在 Unix 上验收")
	}
	state, root := scriptRemovalFixture(t, "synthetic")
	storage := filepath.Join(root, plugins.ScriptDataDirectory)
	if err := os.RemoveAll(storage); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "synthetic.bin")
	writeScriptTestFile(t, outsideFile, []byte("synthetic-outside"))
	if err := os.Symlink(outside, storage); err != nil {
		t.Fatal(err)
	}
	raw := callScriptRemoval(t, state, "script", "synthetic")
	if !bytes.Contains(raw, []byte(`"error":"storage"`)) {
		t.Fatalf("linked storage accepted: %s", raw)
	}
	if grants := plugins.ReadScriptGrants(root); len(grants.Plugins) != 1 || grants.Plugins[0].ID != "other" {
		t.Fatal("storage failure restored authorization")
	}
	if info, err := os.Stat(filepath.Join(root, "script", "synthetic")); err != nil || !info.IsDir() {
		t.Fatal("storage failure still removed the pack")
	}
	data, err := os.ReadFile(outsideFile)
	if err != nil || string(data) != "synthetic-outside" {
		t.Fatal("removal followed external storage directory")
	}
}

func TestPluginsRemoveMissingKindDoesNotChangeScriptState(t *testing.T) {
	state, root := scriptRemovalFixture(t, "synthetic")
	if err := os.RemoveAll(filepath.Join(root, "script")); err != nil {
		t.Fatal(err)
	}
	if raw := callScriptRemoval(t, state, "script", "synthetic"); string(raw) != `{"ok":true,"value":null}` {
		t.Fatal(string(raw))
	}
	if grants := plugins.ReadScriptGrants(root); grants.Revision != plugins.MaxScriptRevision-2 || len(grants.Plugins) != 2 {
		t.Fatal("missing kind changed authorization")
	}
	if epoch := readScriptTestDocument(t, root)["plugins"].(map[string]any)["synthetic"].(map[string]any)["storage_epoch"]; epoch != uint64(2) {
		t.Fatal("missing kind changed storage epoch")
	}
	if _, err := os.Stat(filepath.Join(root, pluginPacksLock)); !os.IsNotExist(err) {
		t.Fatal("missing kind created a lock")
	}
}

func TestPluginsRemoveUnreadableDirectoryIsMovedAside(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("目录搜索权限在 Unix 上验收")
	}
	state, root := scriptRemovalFixture(t, "synthetic")
	parent := filepath.Join(root, "script")
	pack := filepath.Join(parent, "synthetic")
	t.Cleanup(func() {
		entries, _ := os.ReadDir(parent)
		for _, entry := range entries {
			if entry.IsDir() {
				_ = os.Chmod(filepath.Join(parent, entry.Name()), 0700)
			}
		}
	})
	if err := os.Chmod(pack, 0); err != nil {
		t.Fatal(err)
	}
	if directory, err := os.Open(pack); err == nil {
		directory.Close()
		t.Skip("当前用户可以读取无权限目录")
	}
	raw := callScriptRemoval(t, state, "script", "synthetic")
	if !bytes.Contains(raw, []byte(`"error":"storage"`)) {
		t.Fatalf("unreadable directory cleanup: %s", raw)
	}
	if _, err := os.Lstat(pack); !os.IsNotExist(err) {
		t.Fatalf("unreadable package was not moved aside: %v", err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), ".old-synthetic-") || !entries[0].IsDir() {
		t.Fatalf("unexpected leftover: %v err=%v", entries, err)
	}
	if grants := plugins.ReadScriptGrants(root); len(grants.Plugins) != 1 || grants.Plugins[0].ID != "other" {
		t.Fatal("package cleanup failure restored authorization")
	}
	if _, err := os.Lstat(filepath.Join(root, plugins.ScriptDataDirectory, "synthetic.bin")); !os.IsNotExist(err) {
		t.Fatalf("package cleanup failure retained storage: %v", err)
	}
}

func TestPluginsRemoveMalformedActionIsRejectedInGo(t *testing.T) {
	state := t.TempDir()
	for _, action := range []map[string]any{
		{"operation": "remove"}, {"operation": "remove", "kind": "script"}, {"operation": "remove", "id": "synthetic"},
		{"operation": "remove", "kind": "script", "id": nil}, {"operation": "remove", "kind": "script", "id": "synthetic", "extra": true},
	} {
		rust := &pluginsRemoveRustRecorder{}
		raw := pluginCatalogCall(t, map[string]any{"state_root": state, "action": action}, rust)
		if rust.called || !strings.Contains(string(raw), `"error":"invalid"`) {
			t.Fatalf("malformed action reached native dispatcher: %s", raw)
		}
	}
}
