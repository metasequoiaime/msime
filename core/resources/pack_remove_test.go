package resources

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveResourcePackRemovesPublishedDirectPack(t *testing.T) {
	state := t.TempDir()
	packRoot := filepath.Join(state, "resource-packs", "japanese")
	if err := os.MkdirAll(packRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packRoot, "msime-model.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	removed, err := RemoveResourcePack(state, "japanese")
	if err != nil || !removed {
		t.Fatalf("removed=%v err=%v", removed, err)
	}
	if _, err := os.Lstat(packRoot); !os.IsNotExist(err) {
		t.Fatalf("pack remains, err=%v", err)
	}
}
