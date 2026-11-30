package catalog

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func loadWindowManifest(t *testing.T, schema int, base, window string) (*SkinSummary, error) {
	t.Helper()
	root := writeWindowManifest(t, schema, base, window, map[string][]byte{"image.png": []byte("测试资源")})
	return Load(root, "window-test")
}

func writeWindowManifest(t *testing.T, schema int, base, window string, images map[string][]byte) string {
	t.Helper()
	root := t.TempDir()
	directory := filepath.Join(root, "window-test")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := fmt.Sprintf(`schema_version = %d
id = "window-test"
name = "Window"
version = "1"
base = %q
[supports]
layouts = ["horizontal"]
themes = ["light"]
[candidate_window]
%s
`, schema, base, window)
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	for filename, contents := range images {
		if err := os.WriteFile(filepath.Join(directory, filename), contents, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestLoadReadsCanvasInsetsAndLineGap(t *testing.T) {
	got, err := loadWindowManifest(t, 2, "canvas", `
content_insets_dip = { top = 200, right = 500, left = 10.5 }
line_gap_dip = 100
outer_insets_dip = { bottom = 500 }
`)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if got.MinWidthDip != 0 || got.ContentInsetsDip == nil || *got.ContentInsetsDip != (SkinInsets{Top: 200, Right: 500, Left: 10.5}) ||
		got.OuterInsetsDip == nil || *got.OuterInsetsDip != (SkinInsets{Bottom: 500}) || got.LineGapDip == nil || *got.LineGapDip != 100 {
		t.Fatalf("canvas geometry = %#v", got)
	}
}

func TestLoadIgnoresCanvasFieldsOnSystemBase(t *testing.T) {
	got, err := loadWindowManifest(t, 2, "system", `
line_gap_dip = "无效"
decorations = false
border_image = false
`)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	want := []string{`candidate_window.border_image, candidate_window.line_gap_dip, candidate_window.decorations only apply with base = "canvas" and schema_version = 2; ignored`}
	if got.LineGapDip != nil || got.BorderImage != nil || len(got.Decorations) != 0 || !reflect.DeepEqual(got.Notices, want) {
		t.Fatalf("system window = %#v, notices=%q", got, got.Notices)
	}
}

func TestLoadReadsDecorationMotionWithoutImage(t *testing.T) {
	got, err := loadWindowManifest(t, 2, "system", `
[candidate_window.decoration]
top_inset_dip = 24.5
width_dip = 60
align = "center"
motion = "sway"
motion_period_ms = 8000
candidate_overlay = false
candidate_overlay_index = "无效但已禁用"
`)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if got.DecorationTopDip != 24.5 || got.DecorationWidthDip != 60 || got.DecorationAlign != DecorationAlignCenter ||
		got.DecorationMotion != DecorationMotionSway || got.DecorationMotionPeriodMs != 8000 ||
		got.DecorationCandidate != nil || got.DecorationFrames != 0 {
		t.Fatalf("decoration = %#v", got)
	}

	got, err = loadWindowManifest(t, 1, "system", "")
	if err != nil || got.DecorationMotion != DecorationMotionNone || got.DecorationMotionPeriodMs != 3000 {
		t.Fatalf("default decoration=%#v err=%v", got, err)
	}
}

func TestLoadRejectsInvalidWindowResources(t *testing.T) {
	for _, tc := range []struct {
		name   string
		schema int
		base   string
		window string
		want   string
	}{
		{"minimum width", 2, "system", "min_width_dip = false", "invalid min_width_dip"},
		{"content inset", 2, "canvas", "content_insets_dip = { bottom = 201 }", "invalid content_insets_dip"},
		{"outer inset", 2, "canvas", "outer_insets_dip = false", "invalid outer_insets_dip"},
		{"line gap", 2, "canvas", "line_gap_dip = 101", "invalid line_gap_dip"},
		{"decoration geometry", 2, "system", "[candidate_window.decoration]\nwidth_dip = 60", "invalid decoration"},
		{"image type", 2, "system", "[candidate_window.decoration]\nimage = 1", "image must be a string"},
		{"motion on schema 1", 1, "system", "[candidate_window.decoration]\ntop_inset_dip = 24\nwidth_dip = 60\nmotion = 'none'", "decoration motion requires schema_version 2"},
		{"motion without decoration", 2, "system", "[candidate_window.decoration]\nmotion = 'none'", "invalid decoration motion"},
		{"motion period", 2, "system", "[candidate_window.decoration]\ntop_inset_dip = 24\nwidth_dip = 60\nmotion_period_ms = 1199", "invalid decoration motion_period_ms"},
		{"background opacity", 2, "system", "[candidate_window.background]\nimage = 'image.png'\nopacity = 2", "invalid background"},
		{"background missing", 2, "system", "[candidate_window.background]\nimage = 'missing.png'", "invalid background"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadWindowManifest(t, tc.schema, tc.base, tc.window)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("err=%v, want %q", err, tc.want)
			}
		})
	}
}

func TestLoadAcceptsLegacyWindowImages(t *testing.T) {
	for _, tc := range []struct{ base, window string }{
		{"system", "[candidate_window.background]\nimage = 'image.png'"},
		{"system", "[candidate_window.decoration]\ntop_inset_dip = 24\nwidth_dip = 60\nimage = 'image.png'"},
		{"canvas", "border_image = { source = 'image.png', slice_dip = [1] }"},
	} {
		if got, err := loadWindowManifest(t, 2, tc.base, tc.window); got == nil || err != nil {
			t.Fatalf("%q: summary=%#v err=%v", tc.window, got, err)
		}
	}
}
