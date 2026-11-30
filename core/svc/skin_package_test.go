package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"msime/core/wire"
)

func TestSkinPackageUsesGoForBasicManifest(t *testing.T) {
	root := t.TempDir()
	packageRoot := filepath.Join(root, "basic")
	if err := os.MkdirAll(packageRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nid = 'basic'\nname = 'Basic'\nversion = '1'\nbase = 'system'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"
	if err := os.WriteFile(filepath.Join(packageRoot, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	skinPackageRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "skin_package", []byte(`{"directory":"`+root+`","id":"basic"}`))
	if err != nil || string(raw)[:10] != `{"ok":true` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestSkinPackageUsesGoForPNGDecoration(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "images")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `schema_version = 2
id = "images"
name = "Images"
version = "1"
base = "system"
[supports]
layouts = ["vertical"]
themes = ["light"]
[candidate_window.decoration]
top_inset_dip = 24
width_dip = 60
image = "image.png"
motion = "float"
`
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	var file bytes.Buffer
	if err := png.Encode(&file, image.NewGray(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "image.png"), file.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	skinPackageRegister(c, &Deps{Rust: themeResolveCaller(func(context.Context, string, []byte) ([]byte, error) {
		t.Fatal("PNG 装饰调用了 Rust")
		return nil, nil
	})})
	request, err := json.Marshal(map[string]string{"directory": root, "id": "images"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "skin_package", request)
	if err != nil || !containsJSON(raw, `"decorationFrames":1`) || !containsJSON(raw, `"decorationMotion":"float"`) {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}
