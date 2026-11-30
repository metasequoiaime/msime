package catalog

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestScanReadsSimplePackageAndSortsCatalog(t *testing.T) {
	root := t.TempDir()
	for _, item := range []struct{ folder, id, name string }{{"z", "z", "Zed"}, {"a", "a", "Alpha"}} {
		directory := filepath.Join(root, item.folder)
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := "schema_version = 1\nid = '" + item.id + "'\nname = '" + item.name + "'\nversion = '1.0'\nbase = 'night'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"
		if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	value := Scan(root)
	if len(value.Packages) != 2 || value.Packages[0].Name != "Alpha" {
		t.Fatalf("catalog = %#v", value)
	}
}

func TestScanReadsAnimationManifest(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "advanced")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 2\nid = 'advanced'\nname = 'Advanced'\nversion = '1'\nbase = 'system'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n[animation]\nenter = 'fade'\n"
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	value := Scan(root)
	if len(value.Packages) != 1 || value.Packages[0].Animation.Enter != SkinAnimationFade || value.Packages[0].Animation.Exit != SkinAnimationFade || value.Packages[0].Animation.Selection != SkinAnimationSpring {
		t.Fatalf("animation catalog = %#v", value)
	}
}

func TestLoadReadsToolbarStylesheetAndRejectsReservedPackages(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "demo")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nid = 'demo'\nname = 'Demo'\nversion = '1'\nbase = 'system'\ntoolbar_stylesheet = 'toolbar.css'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "toolbar.css"), []byte(".toolbar {}"), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err := Load(root, "demo")
	if err != nil || value.ToolbarStylesheet == nil || *value.ToolbarStylesheet != "toolbar.css" {
		t.Fatalf("package=%#v err=%v", value, err)
	}
	reserved := filepath.Join(root, "system")
	if err := os.MkdirAll(reserved, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(reserved, "skin.toml"), []byte(strings.ReplaceAll(manifest, "demo", "system")), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root, "system"); err == nil {
		t.Fatalf("reserved package accepted: err=%v", err)
	}
}

func TestLoadReadsLicenseMetadata(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "licensed")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nid = 'licensed'\nname = 'Licensed'\nversion = '1'\nbase = 'system'\n[license]\ncode = 'MIT'\nassets = 'CC0-1.0'\nsource = 'synthetic'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err := Load(root, "licensed")
	if err != nil || value.License == nil || *value.License.Code != "MIT" || *value.License.Assets != "CC0-1.0" || *value.License.Source != "synthetic" {
		t.Fatalf("package=%#v err=%v", value, err)
	}
	invalid := filepath.Join(root, "invalid")
	if err := os.MkdirAll(invalid, 0o700); err != nil {
		t.Fatal(err)
	}
	bad := strings.ReplaceAll(strings.ReplaceAll(manifest, "licensed", "invalid"), "code = 'MIT'", "code = 7")
	if err := os.WriteFile(filepath.Join(invalid, "skin.toml"), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root, "invalid"); err == nil {
		t.Fatalf("invalid license accepted: err=%v", err)
	}
}

func TestLoadReadsCandidateWindowStyleFields(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "styled")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nid = 'styled'\nname = 'Styled'\nversion = '1'\nbase = 'system'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\nborder_width_dip = 4\nitem_corner_radius_dip = 16\nshadow = 'strong'\nbackdrop = 'mica'\nfont_family = '示例字体'\npage_arrows = true\nfit_content = true\nexpand_panel = false\nexpand_rows = 8\n"
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err := Load(root, "styled")
	if err != nil {
		t.Fatalf("package=%#v err=%v", value, err)
	}
	if *value.BorderWidthDip != 4 || *value.ItemCornerRadiusDip != 16 || *value.Shadow != "strong" || *value.Backdrop != "mica" || *value.FontFamily != "示例字体" || !*value.PageArrows || !*value.FitContent || *value.ExpandPanel || *value.ExpandRows != 8 {
		t.Fatalf("candidate window styles = %#v", value)
	}
}

func TestLoadRejectsInvalidCandidateWindowStyleFields(t *testing.T) {
	root := t.TempDir()
	base := "schema_version = 1\nid = 'invalid'\nname = 'Invalid'\nversion = '1'\nbase = 'system'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n%s\n"
	for _, invalid := range []string{
		"border_width_dip = 4.5",
		"item_corner_radius_dip = -1",
		"shadow = 'heavy'",
		"backdrop = 'blur'",
		"font_family = 'A, B'",
		"page_arrows = 1",
		"fit_content = 'yes'",
		"expand_panel = []",
		"expand_rows = 9",
	} {
		directory := filepath.Join(root, "invalid")
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := fmt.Sprintf(base, invalid)
		if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
		if value, err := Load(root, "invalid"); err == nil || value != nil {
			t.Fatalf("invalid %q accepted: value=%#v err=%v", invalid, value, err)
		}
		if err := os.Remove(filepath.Join(directory, "skin.toml")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoadReadsAnimationDefaultsAndOverrides(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "animated")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `schema_version = 2
id = "animated"
name = "Animated"
version = "1"
base = "system"
[supports]
layouts = ["vertical"]
themes = ["light"]
[candidate_window]
min_width_dip = 10
[animation]
enter = "glow"
stagger_ms = 0
duration_ms = 600
`
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err := Load(root, "animated")
	if err != nil {
		t.Fatalf("package=%#v err=%v", value, err)
	}
	if value.Animation.Enter != SkinAnimationGlow || value.Animation.Exit != SkinAnimationFade || value.Animation.Selection != SkinAnimationSpring || value.Animation.DurationMs != 600 || value.Animation.StaggerMs != 0 || !value.Animation.Declared.Enter || value.Animation.Declared.Exit || value.Animation.Declared.Selection {
		t.Fatalf("animation = %#v", value.Animation)
	}

	directory = filepath.Join(root, "defaults")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest = strings.ReplaceAll(manifest, "animated", "defaults")
	manifest = strings.ReplaceAll(manifest, "[animation]\nenter = \"glow\"\nstagger_ms = 0\nduration_ms = 600\n", "")
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err = Load(root, "defaults")
	if err != nil || value.Animation.Enter != SkinAnimationFadeScale || value.Animation.Exit != SkinAnimationFade || value.Animation.Selection != SkinAnimationSpring || value.Animation.DurationMs != 180 || value.Animation.StaggerMs != 14 || value.Animation.Declared != (SkinAnimationDeclared{}) {
		t.Fatalf("default animation = value=%#v err=%v", value, err)
	}
}

func TestLoadRejectsInvalidAnimation(t *testing.T) {
	root := t.TempDir()
	base := `schema_version = 2
id = "invalid-animation"
name = "Invalid animation"
version = "1"
base = "system"
[supports]
layouts = ["vertical"]
themes = ["light"]
[candidate_window]
min_width_dip = 10
[animation]
%s
`
	for index, invalid := range []string{
		`enter = "bounce"`,
		`exit = 1`,
		`duration_ms = 39`,
		`stagger_ms = 81`,
		`duration_ms = "180"`,
	} {
		directory := filepath.Join(root, fmt.Sprintf("invalid-%d", index))
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := strings.ReplaceAll(fmt.Sprintf(base, invalid), "invalid-animation", fmt.Sprintf("invalid-%d", index))
		if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
		if value, err := Load(root, fmt.Sprintf("invalid-%d", index)); err == nil || value != nil {
			t.Fatalf("invalid %q accepted: value=%#v err=%v", invalid, value, err)
		}
	}

	directory := filepath.Join(root, "schema-one")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := strings.ReplaceAll(strings.ReplaceAll(base, "schema_version = 2", "schema_version = 1"), "invalid-animation", "schema-one")
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if value, err := Load(root, "schema-one"); err == nil || value != nil {
		t.Fatalf("schema 1 animation accepted: value=%#v err=%v", value, err)
	}
}

func TestLoadReadsCandidatePaletteFields(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "palette-pack")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `schema_version = 1
id = "palette-pack"
name = "Palette pack"
version = "1"
base = "system"
[supports]
layouts = ["vertical"]
themes = ["light"]
[candidate_window]
min_width_dip = 10
[candidate.dark]
translation_pos = "above"
translation_separator = " / "
candidate_text = "#112233"
preedit_text = "#223344"
preedit_caret = "#334455"
selected_text = "#445566"
selected_number = "#556677"
selected_translation = "#667788"
selected_translation_pos = "#778899"
selected_translation_separator = "#8899AA"
selected_bar = "#99AABB"
preedit_background = "rgba(1, 2, 3, .4)"
preedit_divider = "#AABBCC"
page_arrow_divider = "#BBCCDD"
backdrop_opacity = 0.5
backdrop_luminosity = 1
show_selected_bar = false
[candidate.dark.menu]
background = "#FFFFFF"
border = "#010203"
text = "#040506"
hover = "rgba(7, 8, 9, .5)"
`
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err := Load(root, "palette-pack")
	if err != nil {
		t.Fatalf("package=%#v err=%v", value, err)
	}
	palette := value.Candidate.Dark
	if palette.TranslationPos == nil || *palette.TranslationPos != "above" || palette.SelectedBar == nil || *palette.SelectedBar != "#99AABB" || palette.BackdropOpacity == nil || *palette.BackdropOpacity != 0.5 || palette.BackdropLuminosity == nil || *palette.BackdropLuminosity != 1 || palette.ShowSelectedBar == nil || *palette.ShowSelectedBar {
		t.Fatalf("candidate palette = %#v", palette)
	}
	if palette.Menu == nil || palette.Menu.Background == nil || *palette.Menu.Background != "#FFFFFF" || palette.Menu.Hover == nil || *palette.Menu.Hover != "rgba(7, 8, 9, .5)" {
		t.Fatalf("candidate menu = %#v", palette.Menu)
	}
}

func TestLoadRejectsInvalidCandidatePaletteFields(t *testing.T) {
	root := t.TempDir()
	base := `schema_version = 1
id = "invalid-palette"
name = "Invalid palette"
version = "1"
base = "system"
[supports]
layouts = ["vertical"]
themes = ["light"]
[candidate_window]
min_width_dip = 10
[candidate.dark]
%s
`
	for index, invalid := range []string{
		"translation_pos = 1",
		"backdrop_opacity = 2",
		"show_selected_bar = 1",
		"accent = 'red;'",
		"[candidate.dark.menu]\nbackground = false",
	} {
		directory := filepath.Join(root, fmt.Sprintf("invalid-palette-%d", index))
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := strings.ReplaceAll(fmt.Sprintf(base, invalid), "invalid-palette", fmt.Sprintf("invalid-palette-%d", index))
		if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
		if value, err := Load(root, fmt.Sprintf("invalid-palette-%d", index)); err == nil || value != nil {
			t.Fatalf("invalid %q accepted: value=%#v err=%v", invalid, value, err)
		}
	}
}

func TestLoadReadsBarToolbar(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "toolbar-pack")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `schema_version = 1
id = "toolbar-pack"
name = "Toolbar pack"
version = "1"
base = "system"
[supports]
layouts = ["vertical"]
themes = ["dark", "light"]
[candidate_window]
min_width_dip = 10
[toolbar]
corner_radius_dip = 8
icon_corner_radius_dip = 6
[toolbar.dark]
background = "#123"
border = "rgba(1, 2, 3, 0.5)"
handle = "transparent"
divider = "#ABCDEF"
icon = "#01020304"
hover = "not a colour"
[toolbar.light]
background = "#FFFFFF"
`
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err := Load(root, "toolbar-pack")
	if err != nil {
		t.Fatalf("package=%#v err=%v", value, err)
	}
	if value.Toolbar.CornerRadiusDip == nil || *value.Toolbar.CornerRadiusDip != 8 || value.ToolbarIconCornerRadiusDip == nil || *value.ToolbarIconCornerRadiusDip != 6 {
		t.Fatalf("toolbar radii = toolbar=%#v icon=%v", value.Toolbar, value.ToolbarIconCornerRadiusDip)
	}
	if value.Toolbar.Dark.Background == nil || *value.Toolbar.Dark.Background != "#112233" || value.Toolbar.Dark.Border == nil || *value.Toolbar.Dark.Border != "#01020380" || value.Toolbar.Dark.Handle == nil || *value.Toolbar.Dark.Handle != "#00000000" || value.Toolbar.Dark.Divider == nil || *value.Toolbar.Dark.Divider != "#ABCDEF" || value.Toolbar.Dark.Icon == nil || *value.Toolbar.Dark.Icon != "#01020304" || value.Toolbar.Dark.Hover != nil || value.Toolbar.Light.Background == nil || *value.Toolbar.Light.Background != "#FFFFFF" {
		t.Fatalf("toolbar palettes = %#v", value.Toolbar)
	}
}

func TestLoadRejectsMissingToolbarImage(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "image-toolbar")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `schema_version = 2
id = "image-toolbar"
name = "Image toolbar"
version = "1"
base = "system"
[supports]
layouts = ["vertical"]
themes = ["light"]
[candidate_window]
min_width_dip = 10
[toolbar]
mode = "image"
image = "toolbar.png"
image_width_dip = 100
image_height_dip = 30
`
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if value, err := Load(root, "image-toolbar"); err != errImageUnavailable || value != nil {
		t.Fatalf("missing image: value=%#v err=%v", value, err)
	}
}

func TestLoadRejectsInvalidBarToolbar(t *testing.T) {
	root := t.TempDir()
	base := `schema_version = 1
id = "invalid-toolbar"
name = "Invalid toolbar"
version = "1"
base = "system"
[supports]
layouts = ["vertical"]
themes = ["light"]
[candidate_window]
min_width_dip = 10
[toolbar]
%s
`
	for index, invalid := range []string{
		`mode = "other"`,
		`corner_radius_dip = 33`,
		`icon_corner_radius_dip = 17`,
		"[toolbar.dark]\nbackground = 'red;'",
		"[toolbar.dark]\nbackground = 1",
		fmt.Sprintf("[toolbar.dark]\nbackground = '%s'", strings.Repeat("a", 81)),
	} {
		directory := filepath.Join(root, fmt.Sprintf("invalid-%d", index))
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := strings.ReplaceAll(fmt.Sprintf(base, invalid), "invalid-toolbar", fmt.Sprintf("invalid-%d", index))
		if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
		if value, err := Load(root, fmt.Sprintf("invalid-%d", index)); err == nil || value != nil {
			t.Fatalf("invalid %q accepted: value=%#v err=%v", invalid, value, err)
		}
	}
}

func TestLoadReadsNonImagePreview(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "preview-pack")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `schema_version = 1
id = "preview-pack"
name = "Preview pack"
version = "1"
base = "system"
preview = "skin.toml"
[supports]
layouts = ["vertical"]
themes = ["light"]
[candidate_window]
min_width_dip = 10
`
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err := Load(root, "preview-pack")
	if err != nil || value.Preview == nil || *value.Preview != "skin.toml" {
		t.Fatalf("preview = value=%#v err=%v", value, err)
	}
}

func TestLoadAcceptsLegacyPreview(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "image-preview")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `schema_version = 1
id = "image-preview"
name = "Image preview"
version = "1"
base = "system"
preview = "preview.png"
[supports]
layouts = ["vertical"]
themes = ["light"]
[candidate_window]
min_width_dip = 10
`
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "preview.png"), []byte("synthetic image"), 0o600); err != nil {
		t.Fatal(err)
	}
	if value, err := Load(root, "image-preview"); err != nil || value.Preview == nil || *value.Preview != "preview.png" {
		t.Fatalf("legacy preview: value=%#v err=%v", value, err)
	}
}

func TestLoadRejectsInvalidPreview(t *testing.T) {
	root := t.TempDir()
	base := `schema_version = 1
id = "invalid-preview"
name = "Invalid preview"
version = "1"
base = "system"
preview = %s
[supports]
layouts = ["vertical"]
themes = ["light"]
[candidate_window]
min_width_dip = 10
`
	for index, invalid := range []string{"1", "''", fmt.Sprintf("'%s'", strings.Repeat("a", 257)), "'../preview.txt'", "'missing.txt'"} {
		directory := filepath.Join(root, fmt.Sprintf("invalid-%d", index))
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := strings.ReplaceAll(fmt.Sprintf(base, invalid), "invalid-preview", fmt.Sprintf("invalid-%d", index))
		if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
		if value, err := Load(root, fmt.Sprintf("invalid-%d", index)); err == nil || value != nil {
			t.Fatalf("invalid %q accepted: value=%#v err=%v", invalid, value, err)
		}
	}
}

func TestLoadResolvesFactoryLayoutAndPackageOverrides(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "fluent-pack")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `schema_version = 1
id = "fluent-pack"
name = "Fluent pack"
version = "1"
base = "fluent"
[supports]
layouts = ["horizontal", "vertical"]
themes = ["light", "dark"]
[candidate_window]
min_width_dip = 10
padding = "1em"
item_gap = 0
selected_bar_inside = true
[candidate_window.horizontal]
item_min_width = "3em"
[candidate_window.vertical]
item_gap = "0.5em"
`
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err := Load(root, "fluent-pack")
	if err != nil {
		t.Fatalf("package=%#v err=%v", value, err)
	}
	if value.ResolvedLayout == nil {
		t.Fatal("factory layout was not resolved")
	}
	layout := value.ResolvedLayout
	if layout.CornerRadiusDip != 6 || layout.BorderWidthDip != 1.5 || layout.ExpandRows != 4 {
		t.Fatalf("factory scalar defaults = %#v", layout)
	}
	if layout.Geometry.Padding == nil || !layout.Geometry.Padding.Em || layout.Geometry.Padding.Value != 1 || layout.Geometry.ItemGap == nil || layout.Geometry.ItemGap.Value != 0 || layout.Geometry.SelectedBarInside == nil || !*layout.Geometry.SelectedBarInside {
		t.Fatalf("common package overrides = %#v", layout.Geometry)
	}
	if layout.Horizontal.ItemMinWidth == nil || !layout.Horizontal.ItemMinWidth.Em || layout.Horizontal.ItemMinWidth.Value != 3 {
		t.Fatalf("horizontal package override = %#v", layout.Horizontal)
	}
	if layout.Vertical.ItemGap == nil || !layout.Vertical.ItemGap.Em || layout.Vertical.ItemGap.Value != 0.5 {
		t.Fatalf("vertical package override = %#v", layout.Vertical)
	}
	if value.Geometry.Padding == nil || !value.Geometry.Padding.Em || value.Geometry.Padding.Value != 1 || value.Horizontal.ItemMinWidth == nil {
		t.Fatalf("raw geometry was not preserved = %#v", value)
	}
}

func TestLoadReadsAllCandidateWindowGeometry(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "geometry-pack")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `schema_version = 1
id = "geometry-pack"
name = "Geometry pack"
version = "1"
base = "system"
[supports]
layouts = ["horizontal", "vertical"]
themes = ["light"]
[candidate_window]
min_width_dip = 10
padding = "1.5em"
item_gap = 2
item_extra_height = 3
number_inset = 4
item_padding_right = 5
item_min_width = "6em"
number_gap = 7
number_scale = 0.8
selected_bar_width = 8
selected_bar_height_em = 0.9
selected_bar_inside = true
item_corners_follow_card = false
justify_rows = true
trim_hidden_preedit_gap = true
page_arrow_style = "triangle"
preedit_margin_dip = [1, 2, 3, 4]
[candidate_window.horizontal]
item_gap = "0.5em"
[candidate_window.vertical]
padding = 6
`
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err := Load(root, "geometry-pack")
	if err != nil {
		t.Fatalf("package=%#v err=%v", value, err)
	}
	geometry := value.Geometry
	numberScale := 0.8
	selectedBarHeight := 0.9
	selectedBarInside := true
	itemCornersFollowCard := false
	justifyRows := true
	trimHiddenPreeditGap := true
	pageArrowStyle := "triangle"
	expected := SkinGeometry{
		Padding:               &SkinLength{Value: 1.5, Em: true},
		ItemGap:               &SkinLength{Value: 2},
		ItemExtraHeight:       &SkinLength{Value: 3},
		NumberInset:           &SkinLength{Value: 4},
		ItemPaddingRight:      &SkinLength{Value: 5},
		ItemMinWidth:          &SkinLength{Value: 6, Em: true},
		NumberGap:             &SkinLength{Value: 7},
		NumberScale:           &numberScale,
		SelectedBarWidth:      &SkinLength{Value: 8},
		SelectedBarHeightEm:   &selectedBarHeight,
		SelectedBarInside:     &selectedBarInside,
		ItemCornersFollowCard: &itemCornersFollowCard,
		JustifyRows:           &justifyRows,
		TrimHiddenPreeditGap:  &trimHiddenPreeditGap,
		PageArrowStyle:        &pageArrowStyle,
		PreeditMarginDip:      &SkinInsets{Top: 1, Right: 2, Bottom: 3, Left: 4},
	}
	if !reflect.DeepEqual(geometry, expected) {
		t.Fatalf("geometry = %#v", geometry)
	}
	if value.Horizontal.ItemGap == nil || !value.Horizontal.ItemGap.Em || value.Horizontal.ItemGap.Value != 0.5 || value.Vertical.Padding == nil || value.Vertical.Padding.Value != 6 {
		t.Fatalf("directional geometry = horizontal=%#v vertical=%#v", value.Horizontal, value.Vertical)
	}
}

func TestLoadRejectsInvalidCandidateWindowGeometry(t *testing.T) {
	root := t.TempDir()
	base := `schema_version = 1
id = "invalid-geometry"
name = "Invalid geometry"
version = "1"
base = "system"
[supports]
layouts = ["vertical"]
themes = ["light"]
[candidate_window]
min_width_dip = 10
%s
`
	for index, invalid := range []string{
		`padding = "5em"`,
		`item_min_width = 501`,
		`number_scale = 3`,
		`selected_bar_height_em = -1`,
		`selected_bar_inside = "yes"`,
		`page_arrow_style = "square"`,
		`preedit_margin_dip = [1, 2, 3]`,
	} {
		directory := filepath.Join(root, fmt.Sprintf("invalid-%d", index))
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := strings.ReplaceAll(fmt.Sprintf(base, invalid), "invalid-geometry", fmt.Sprintf("invalid-%d", index))
		if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
		if value, err := Load(root, fmt.Sprintf("invalid-%d", index)); err == nil || value != nil {
			t.Fatalf("invalid %q accepted: value=%#v err=%v", invalid, value, err)
		}
	}
}

func TestLoadResolvesCanvasLayoutWithFluentSwitches(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "canvas-pack")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `schema_version = 2
id = "canvas-pack"
name = "Canvas pack"
version = "1"
base = "canvas"
[supports]
layouts = ["horizontal"]
themes = ["light"]
[candidate_window]
min_width_dip = 10
`
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err := Load(root, "canvas-pack")
	if err != nil || value.ResolvedLayout == nil {
		t.Fatalf("package=%#v err=%v", value, err)
	}
	if value.ResolvedLayout.CornerRadiusDip != 0 || value.ResolvedLayout.Shadow == nil || *value.ResolvedLayout.Shadow != "none" || value.ResolvedLayout.PageArrows {
		t.Fatalf("canvas layout = %#v", value.ResolvedLayout)
	}
	if value.ResolvedLayout.Geometry.Padding == nil || value.ResolvedLayout.Geometry.Padding.Value != 5 {
		t.Fatalf("canvas factory geometry = %#v", value.ResolvedLayout.Geometry)
	}
}
