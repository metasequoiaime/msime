package folder

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestImportReplacesExistingFolderAndSkipsSymlinks(t *testing.T) {
	parent := t.TempDir()
	source := filepath.Join(parent, "source", "alpha")
	root := filepath.Join(parent, "skins")
	if err := os.MkdirAll(filepath.Join(source, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nid = 'alpha'\nname = 'Alpha'\nversion = '1'\nbase = 'system'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"
	if err := os.WriteFile(filepath.Join(source, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "nested", "new.txt"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "alpha"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "stale.txt"), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}

	id, err := Import(source, root)
	if err != nil || id != "alpha" {
		t.Fatalf("Import = %q, %v", id, err)
	}
	if _, err := os.Stat(filepath.Join(root, "alpha", "stale.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale file remains: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "alpha", "nested", "new.txt")); err != nil || string(got) != "new" {
		t.Fatalf("imported file = %q, err=%v", got, err)
	}
}

func TestImportRejectsInvalidManifestBeforeReplacing(t *testing.T) {
	parent := t.TempDir()
	source := filepath.Join(parent, "source", "alpha")
	root := filepath.Join(parent, "skins", "alpha")
	if err := os.MkdirAll(source, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "skin.toml"), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "skin.toml"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Import(source, filepath.Dir(root))
	if err == nil || err.Error() != "skin_manifest" {
		t.Fatalf("Import error = %v", err)
	}
	if got, readErr := os.ReadFile(filepath.Join(root, "skin.toml")); readErr != nil || string(got) != "old" {
		t.Fatalf("existing package changed: %q, err=%v", got, readErr)
	}
}
