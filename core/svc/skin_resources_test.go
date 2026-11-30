package svc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/wire"
)

type skinResourcesRustMustNotRun struct{}

func (skinResourcesRustMustNotRun) Call(context.Context, string, []byte) ([]byte, error) {
	panic("Rust skin package check was called for a basic package")
}

func writeBasicSkinResourcePackage(t *testing.T, root string) {
	t.Helper()
	skin := filepath.Join(root, "demo")
	if err := os.MkdirAll(skin, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nid = 'demo'\nname = 'Demo'\nversion = '1'\nbase = 'system'\ntoolbar_stylesheet = 'toolbar.css'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"
	if err := os.WriteFile(filepath.Join(skin, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skin, "toolbar.css"), []byte(".toolbar {}"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSkinResourceBasicPackageCheckUsesGo(t *testing.T) {
	root := t.TempDir()
	writeBasicSkinResourcePackage(t, root)
	skin := filepath.Join(root, "demo")
	if err := os.WriteFile(filepath.Join(skin, "sample.png"), []byte{0, 1, 255}, 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	skinResourcesRegister(c, &Deps{Rust: skinResourcesRustMustNotRun{}})
	raw, err := c.Call(context.Background(), "skin_resource", []byte(`{"directory":"`+root+`","id":"demo","relative":"sample.png","kind":"image"}`))
	if err != nil || !containsJSON(raw, `"contentType":"image/png"`) {
		t.Fatalf("resource=%s err=%v", raw, err)
	}
	stylesheet, err := c.Call(context.Background(), "skin_toolbar_stylesheet", []byte(`{"directory":"`+root+`","id":"demo"}`))
	if err != nil || string(stylesheet) != `{"ok":true,"value":".toolbar {}"}` {
		t.Fatalf("stylesheet=%s err=%v", stylesheet, err)
	}
}

func TestSkinResourceReadsImageAsArrayAndBase64(t *testing.T) {
	root := t.TempDir()
	skin := filepath.Join(root, "demo")
	if err := os.MkdirAll(skin, 0o700); err != nil {
		t.Fatal(err)
	}
	data := []byte{0, 1, 255}
	if err := os.WriteFile(filepath.Join(skin, "sample.png"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skin, "preview.png"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	advancedManifest := "schema_version = 1\nid = 'demo'\nname = 'Demo'\nversion = '1'\nbase = 'system'\npreview = 'preview.png'\ntoolbar_stylesheet = 'toolbar.css'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"
	if err := os.WriteFile(filepath.Join(skin, "skin.toml"), []byte(advancedManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skin, "toolbar.css"), []byte("\ufeff.toolbar {}"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	skinResourcesRegister(c, &Deps{Rust: skinResourcesRustMustNotRun{}})
	arrayRaw, err := c.Call(context.Background(), "skin_resource", []byte(`{"directory":"`+root+`","id":"demo","relative":"sample.png","kind":"image"}`))
	if err != nil || !containsJSON(arrayRaw, `"contentType":"image/png"`) || !containsJSON(arrayRaw, `"bytes":[0,1,255]`) {
		t.Fatalf("array=%s err=%v", arrayRaw, err)
	}
	base64Raw, err := c.Call(context.Background(), "skin_resource", []byte(`{"directory":"`+root+`","id":"demo","relative":"sample.png","kind":"image","encoding":"base64"}`))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			BytesBase64 string `json:"bytesBase64"`
		} `json:"value"`
	}
	if err := json.Unmarshal(base64Raw, &envelope); err != nil || !envelope.OK || envelope.Value.BytesBase64 != base64.StdEncoding.EncodeToString(data) {
		t.Fatalf("base64=%s err=%v", base64Raw, err)
	}
	stylesheet, err := c.Call(context.Background(), "skin_toolbar_stylesheet", []byte(`{"directory":"`+root+`","id":"demo"}`))
	if err != nil || string(stylesheet) != `{"ok":true,"value":".toolbar {}"}` {
		t.Fatalf("stylesheet=%s err=%v", stylesheet, err)
	}
}
