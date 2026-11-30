package sync

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"msime/core/prefs"
)

func TestDeleteUnselectedRemovesPackageAndKeepsSyncState(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "skins")
	if err := os.MkdirAll(filepath.Join(root, "alpha"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "asset.txt"), []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	statePath := StatePath(root)
	if err := os.WriteFile(statePath, []byte(`{"packages":{"alpha":{"cloud_id":"synthetic"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	synced, err := DeleteUnselected(root, statePath, prefs.CustomTheme{}, "alpha")
	if err != nil || !synced {
		t.Fatalf("DeleteUnselected = synced %v, err %v", synced, err)
	}
	if _, err := os.Stat(filepath.Join(root, "alpha")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted skin still exists, err=%v", err)
	}
	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("sync state was removed: %v", err)
	}
}

func TestDeleteUnselectedRejectsSelectedPackageBeforeDiskChange(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "skins")
	if err := os.MkdirAll(filepath.Join(root, "alpha"), 0o700); err != nil {
		t.Fatal(err)
	}
	selected := "alpha"

	_, err := DeleteUnselected(root, StatePath(root), prefs.CustomTheme{CandidateSkin: &selected}, selected)
	if err != Error(ErrorInUse) {
		t.Fatalf("DeleteUnselected error = %v, want %s", err, ErrorInUse)
	}
	if _, err := os.Stat(filepath.Join(root, selected)); err != nil {
		t.Fatalf("selected skin changed: %v", err)
	}
}

func TestDeleteUnselectedDistinguishesReservedAndMissingPackages(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "skins")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := DeleteUnselected(root, StatePath(root), prefs.CustomTheme{}, "system"); err != Error(ErrorPackage) {
		t.Fatalf("reserved id error = %v, want %s", err, ErrorPackage)
	}
	if _, err := DeleteUnselected(root, StatePath(root), prefs.CustomTheme{}, "alpha"); err != Error(ErrorNotInstalled) {
		t.Fatalf("missing id error = %v, want %s", err, ErrorNotInstalled)
	}
}
