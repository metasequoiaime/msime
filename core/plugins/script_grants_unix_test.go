//go:build unix

package plugins

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/storage"
)

func TestScriptGrantReorderStaysInOpenedRoot(t *testing.T) {
	root := t.TempDir()
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	document := emptyScriptGrants()
	document.Revision = MaxScriptRevision - 2
	document.Plugins = []ScriptGrant{{ID: "first", Hash: strings.Repeat("0", 64), Granted: []string{}}, {ID: "second", Hash: strings.Repeat("1", 64), Enabled: true, Granted: []string{"read_commit"}}}
	if err := writeScriptGrants(directory, document); err != nil {
		t.Fatal(err)
	}
	moved := root + "-moved"
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(moved) })
	outside := t.TempDir()
	if err := os.Symlink(outside, root); err != nil {
		t.Fatal(err)
	}
	result, err := ReorderScriptGrants(directory, []string{"second"})
	if err != nil || result.Plugins[0].ID != "second" || result.Revision != MaxScriptRevision-1 {
		t.Fatalf("reorder after root replacement: %#v %v", result, err)
	}
	stored := ReadScriptGrants(moved)
	if len(stored.Plugins) != 2 || stored.Plugins[0].ID != "second" || !stored.Plugins[0].Enabled {
		t.Fatalf("original authorization was not updated: %#v", stored)
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatal("authorization followed a replacement root")
	}
	if info, err := os.Stat(filepath.Join(moved, ScriptGrantsFile)); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("authorization file mode: %v %v", info, err)
	}
}
