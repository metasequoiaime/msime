package svc

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/wire"
)

func TestSkinImportUsesGoForBasicManifest(t *testing.T) {
	parent := t.TempDir()
	source := filepath.Join(parent, "picked", "alpha")
	root := filepath.Join(parent, "skins")
	if err := os.MkdirAll(source, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nid = 'alpha'\nname = 'Alpha'\nversion = '1'\nbase = 'system'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"
	if err := os.WriteFile(filepath.Join(source, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}

	c := wire.New(wire.Options{})
	defer c.Close()
	skinImportRegister(c, &Deps{})
	params := `{"source":"` + source + `","directory":"` + root + `"}`
	raw, err := c.Call(context.Background(), "skin_import", []byte(params))
	if err != nil || !strings.Contains(string(raw), `"id":"alpha"`) {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(root, "alpha", "skin.toml")); err != nil {
		t.Fatalf("imported package missing: %v", err)
	}
}
