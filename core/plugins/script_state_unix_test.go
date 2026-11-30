//go:build unix

package plugins

import (
	"os"
	"path/filepath"
	"testing"

	"msime/core/base/storage"
)

func TestScriptSettingsWritesStayInOpenedRoot(t *testing.T) {
	if !Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	root := packageFolder(t, map[string][]byte{})
	pack := filepath.Join(root, "script", "synthetic")
	if err := os.MkdirAll(pack, 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{ManifestName: []byte(scriptManifest("")), "main.wasm": {1}} {
		if err := os.WriteFile(filepath.Join(pack, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, ScriptDataDirectory), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ScriptDataDirectory, "synthetic.bin"), []byte("synthetic-original"), 0600); err != nil {
		t.Fatal(err)
	}
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	moved := root + "-moved"
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(moved) })
	outside := t.TempDir()
	if err := os.Symlink(outside, root); err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateScriptSettings(directory, "", "synthetic", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if epoch, err := ClearScriptData(directory, "synthetic", true); err != nil || epoch != 1 {
		t.Fatalf("clear after path replacement: %d %v", epoch, err)
	}
	if _, err := os.Stat(filepath.Join(moved, ScriptDataDirectory, "synthetic.bin")); !os.IsNotExist(err) {
		t.Fatal("original data remained")
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatal("transaction followed the replacement root")
	}
	info, err := os.Stat(filepath.Join(moved, ScriptSettingsFile))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("settings mode: %v %v", info, err)
	}
}
