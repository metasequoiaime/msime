package voice

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoveLocalModelRemovesKnownModelAndLeftovers(t *testing.T) {
	root := t.TempDir()
	id := localModelsCatalogValue.Models[0].ID
	if err := os.Mkdir(filepath.Join(root, id), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, id, "msime-model.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".old-" + id + "-interrupted", ".staging-" + id + "-interrupted"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := RemoveLocalModel(root, id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, id)); !os.IsNotExist(err) {
		t.Fatalf("model still exists, err=%v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".old-"+id+"-") || strings.HasPrefix(entry.Name(), ".staging-"+id+"-") {
			t.Fatalf("leftover %q", entry.Name())
		}
	}
}

func TestRemoveLocalModelRejectsUnknownAndSymlinkRoot(t *testing.T) {
	root := t.TempDir()
	if err := RemoveLocalModel(root, "unknown-model"); err != ErrLocalModelUnknown {
		t.Fatalf("unknown error = %v", err)
	}
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "models")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := RemoveLocalModel(link, localModelsCatalogValue.Models[0].ID); err != ErrLocalModelInvalidRoot {
		t.Fatalf("symlink root error = %v", err)
	}
}
