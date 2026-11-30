//go:build unix

package svc

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"msime/core/base/storage"
)

func TestPluginsAuthoringSaveRefusesThenReplacesUnreadableDirectory(t *testing.T) {
	state := t.TempDir()
	path := filepath.Join(state, "plugins", "phrase_table", "synthetic")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		entries, _ := os.ReadDir(filepath.Dir(path))
		for _, entry := range entries {
			_ = os.Chmod(filepath.Join(filepath.Dir(path), entry.Name()), 0700)
		}
	})
	pack := authoredFixture("phrase_table")
	if got := authoredSave(t, state, pack, false); string(got) != string(Err("plugin_exists", nil)) {
		t.Fatalf("refuse unreadable directory: %s", got)
	}
	authoredValue(t, authoredSave(t, state, pack, true))
	if data, err := os.ReadFile(filepath.Join(path, "plugin.toml")); err != nil || !bytes.Contains(data, []byte("合成插件")) {
		t.Fatalf("unreadable directory replacement failed: %v", err)
	}
}

func TestPluginsGenerateAuthoredIDSkipsDanglingLink(t *testing.T) {
	path := t.TempDir()
	if err := os.Mkdir(filepath.Join(path, "wordbook"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(path, "absent"), filepath.Join(path, "wordbook", "my-00000000")); err != nil {
		t.Fatal(err)
	}
	root, err := storage.OpenPrivateDirectory(path)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	attempts := byte(0)
	id, err := pluginsGenerateAuthoredID(root, "wordbook", func(data []byte) (int, error) { data[3] = attempts; attempts++; return len(data), nil })
	if err != nil || id != "my-00000001" || attempts != 2 {
		t.Fatalf("dangling link collision: %s, %v, %d attempts", id, err, attempts)
	}
}
