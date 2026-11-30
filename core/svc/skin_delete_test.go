package svc

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/prefs"
	"msime/core/wire"
)

func TestSkinDeleteUsesGoForBasicPackage(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "skins")
	packageRoot := filepath.Join(root, "basic")
	if err := os.MkdirAll(packageRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageRoot, "skin.toml"), []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	prefsDirectory := filepath.Join(parent, "preferences")
	store := prefs.NewPreferencesStore(prefsDirectory)
	if _, err := store.Save(0, prefs.DefaultPreferences()); err != nil {
		t.Fatal(err)
	}

	c := wire.New(wire.Options{})
	defer c.Close()
	skinDeleteRegister(c, &Deps{})
	params := `{"directory":"` + root + `","preferences_directory":"` + prefsDirectory + `","id":"basic"}`
	raw, err := c.Call(context.Background(), "skin_delete", []byte(params))
	if err != nil || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if _, err := os.Stat(packageRoot); !os.IsNotExist(err) {
		t.Fatalf("skin package remains after Go delete: %v", err)
	}
}

func TestSkinDeleteReportsUnreadablePreferences(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "skins")
	if err := os.MkdirAll(filepath.Join(root, "basic"), 0o700); err != nil {
		t.Fatal(err)
	}
	prefsDirectory := filepath.Join(parent, "preferences")
	if err := os.MkdirAll(prefsDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prefsDirectory, "preferences.json"), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	c := wire.New(wire.Options{})
	defer c.Close()
	skinDeleteRegister(c, &Deps{})
	params := `{"directory":"` + root + `","preferences_directory":"` + prefsDirectory + `","id":"basic"}`
	raw, err := c.Call(context.Background(), "skin_delete", []byte(params))
	if err != nil || string(raw) != `{"error":"preferences_unreadable","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestSkinDeleteUsesGoRemovalForImagePreviewPackage(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "skins")
	packageRoot := filepath.Join(root, "advanced")
	if err := os.MkdirAll(packageRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nid = 'advanced'\nname = 'Advanced'\nversion = '1.0'\nbase = 'system'\npreview = 'preview.png'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"
	if err := os.WriteFile(filepath.Join(packageRoot, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageRoot, "preview.png"), []byte("synthetic image"), 0o600); err != nil {
		t.Fatal(err)
	}
	remainingRoot := filepath.Join(root, "remaining")
	if err := os.MkdirAll(remainingRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	remainingManifest := "schema_version = 1\nid = 'remaining'\nname = 'Remaining'\nversion = '1.0'\nbase = 'system'\npreview = 'preview.png'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"
	if err := os.WriteFile(filepath.Join(remainingRoot, "skin.toml"), []byte(remainingManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(remainingRoot, "preview.png"), []byte("synthetic image"), 0o600); err != nil {
		t.Fatal(err)
	}
	prefsDirectory := filepath.Join(parent, "preferences")
	store := prefs.NewPreferencesStore(prefsDirectory)
	if _, err := store.Save(0, prefs.DefaultPreferences()); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	skinDeleteRegister(c, &Deps{Rust: skinResourcesRustMustNotRun{}})
	params := `{"directory":"` + root + `","preferences_directory":"` + prefsDirectory + `","id":"advanced"}`
	raw, err := c.Call(context.Background(), "skin_delete", []byte(params))
	if err != nil || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if _, err := os.Stat(packageRoot); !os.IsNotExist(err) {
		t.Fatalf("advanced skin package remains after Go delete: %v", err)
	}
	if !strings.Contains(string(raw), `"id":"remaining"`) {
		t.Fatalf("response lost remaining legacy package: %s", raw)
	}
	if !strings.Contains(string(raw), `"directory":"`+root+`"`) || !strings.Contains(string(raw), `"synced":false`) {
		t.Fatalf("response lost skin delete fields: %s", raw)
	}
}
