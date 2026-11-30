package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/router"
	"msime/core/wire"
)

func TestThemeCatalogReturnsTheGoThemeTable(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	themeRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "theme_catalog", []byte("null"))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || string(raw[:len(raw)-1]) == "" {
		t.Fatalf("empty theme catalog envelope: %s", raw)
	}
	if string(raw) == `{"error":"unsupported platform","ok":false}` {
		t.Fatal("desktop test compiled for an unsupported platform")
	}
}

func TestAppThemeCatalogReturnsTheGoThemeTable(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	themeRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "app_theme_catalog", []byte("null"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) == `{"error":"unsupported platform","ok":false}` || len(raw) < 100 {
		t.Fatalf("unexpected app theme catalog: %s", raw)
	}
}

func TestResolveAppThemeReturnsTheGoColours(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	themeRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "resolve_app_theme", []byte(`{"app_theme":"siji","month":10,"dark":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"ok":true,"value":{"id":"siji","season":"autumn","accent":"#F3C14F","accent_soft":"#F3C14F40","on_accent":"#3D3014","background":"#1C1910","card":"#28241A","hair":"#2A2F2A","candidate_accent":"#F3C14F"}}` {
		t.Fatalf("got %s", raw)
	}
}

func TestResolveThemeWithoutPackageReturnsBuiltinAndSystemColours(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	themeResolveRegister(c, &Deps{})
	builtin, err := c.Call(context.Background(), "resolve_theme", []byte(`{"global_theme":"ink","dark":true,"layout":"horizontal"}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(builtin) != `{"ok":true,"value":{"id":"ink","source":"builtin","appearance":"dark","candidate":{"surface":"#1A1A1A","border":"#0000001F","text":"#9A9A9A","number":"#9A9A9A","secondary":"#9A9A9A","accent":"#FFFFFF","selected":"#FFFFFF24","selected_text":"#FFFFFF","selected_number":"#9A9A9A","hover":"#9A9A9A0F","show_selected_bar":null},"keyboard":{"background":"#111111","key":"#2A2A2A","function_key":"#1C1C1C","text":"#F2F2F2","secondary":"#9A9A9A","accent":"#FFFFFF","on_accent":"#000000"},"candidate_skin":null}}` {
		t.Fatalf("builtin = %s", builtin)
	}
	system, err := c.Call(context.Background(), "resolve_theme", []byte(`{"global_theme":"system","dark":false,"layout":"vertical"}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(system) != `{"ok":true,"value":{"id":"system","source":"system","appearance":null,"candidate":null,"keyboard":null,"candidate_skin":null}}` {
		t.Fatalf("system = %s", system)
	}
}

func TestResolveThemeWithoutPackageAppliesCustomPickers(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	themeResolveRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "resolve_theme", []byte(`{"global_theme":"custom","dark":false,"layout":"vertical","custom_theme":{"base":"paper","candidate_colors":{"text":"#abcdef","selected":"#010203","selected_text":"#112233"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool            `json:"ok"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	var value struct {
		Candidate         map[string]any `json:"candidate"`
		TouchSelectedText string         `json:"touch_selected_text"`
	}
	if err := json.Unmarshal(envelope.Value, &value); err != nil {
		t.Fatal(err)
	}
	if value.Candidate["text"] != "#ABCDEF" || value.Candidate["selected"] != "#010203" || value.Candidate["selected_text"] != "#112233" || value.Candidate["selected_number"] != "#1122339D" || value.TouchSelectedText != "#112233" {
		t.Fatalf("custom = %s", raw)
	}
}

func TestResolveThemeWithLegacyImagePreviewUsesGo(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	root := t.TempDir()
	packageRoot := filepath.Join(root, "advanced")
	if err := os.MkdirAll(packageRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 2\nid = 'advanced'\nname = 'Advanced'\nversion = '1'\nbase = 'system'\npreview = 'preview.png'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"
	if err := os.WriteFile(filepath.Join(packageRoot, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packageRoot, "preview.png"), []byte("synthetic image"), 0o600); err != nil {
		t.Fatal(err)
	}
	themeResolveRegister(c, &Deps{Rust: skinResourcesRustMustNotRun{}})
	request := `{"global_theme":"custom","dark":false,"layout":"vertical","custom_theme":{"candidate_skin":"advanced"},"skins_directory":"` + root + `"}`
	raw, err := c.Call(context.Background(), "resolve_theme", []byte(request))
	if err != nil || !containsJSON(raw, `"candidate_skin":"advanced"`) {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestResolveThemeWithBasicPackageUsesGoWithoutRust(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	root := t.TempDir()
	packageRoot := filepath.Join(root, "sakura")
	if err := os.MkdirAll(packageRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nid = 'sakura'\nname = 'Sakura'\nversion = '1.0'\nbase = 'paper'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 0\n[candidate.light]\naccent = '#123456'\n"
	if err := os.WriteFile(filepath.Join(packageRoot, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	themeResolveRegister(c, &Deps{Rust: themeResolveCaller(func(context.Context, string, []byte) ([]byte, error) {
		t.Fatal("基础皮肤包解析调用了 Rust")
		return nil, nil
	})})
	request := `{"global_theme":"custom","dark":false,"layout":"vertical","custom_theme":{"candidate_skin":"sakura"},"skins_directory":"` + root + `"}`
	raw, err := c.Call(context.Background(), "resolve_theme", []byte(request))
	if err != nil {
		t.Fatal(err)
	}
	if !containsJSON(raw, `"candidate_skin":"sakura"`) || !containsJSON(raw, `"accent":"#123456"`) {
		t.Fatalf("basic package response = %s", raw)
	}
}

func TestResolveThemeReadsHostCatalogPackageInGo(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	themeResolveRegister(c, &Deps{})
	request := `{"global_theme":"custom","dark":false,"layout":"vertical","custom_theme":{"candidate_skin":"demo"},"package":{"id":"demo","title":"Demo","base":"paper","layouts":["vertical"],"candidate":{"light":{"accent":"#123456","text":"#abcdef","selected":"#010203","selected_text":"#AABBCC","selected_number":"#DDEEFF","show_selected_bar":true}}}}`
	raw, err := c.Call(context.Background(), "resolve_theme", []byte(request))
	if err != nil {
		t.Fatal(err)
	}
	if !containsJSON(raw, `"candidate_skin":"demo"`) || !containsJSON(raw, `"accent":"#123456"`) || !containsJSON(raw, `"selected_text":"#AABBCC"`) || !containsJSON(raw, `"selected_number":"#DDEEFF"`) || !containsJSON(raw, `"show_selected_bar":true`) {
		t.Fatalf("package response = %s", raw)
	}
	invalid := `{"global_theme":"custom","dark":false,"layout":"vertical","custom_theme":{"candidate_skin":"demo"},"package":{"id":"demo","title":"Demo","base":"paper","layouts":["vertical"],"themes":["light"]}}`
	raw, err = c.Call(context.Background(), "resolve_theme", []byte(invalid))
	if err != nil || string(raw) != `{"error":"invalid candidate skin catalog entry","ok":false}` {
		t.Fatalf("invalid package = %s err=%v", raw, err)
	}
}

type themeResolveCaller func(context.Context, string, []byte) ([]byte, error)

func (f themeResolveCaller) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	return f(ctx, method, params)
}

var _ router.Caller = themeResolveCaller(nil)
