package catalog

import (
	"reflect"
	"testing"
)

func TestLoadReadsImageToolbarAndItsLayout(t *testing.T) {
	image := testSkinPNG(t, 2048, 2048)
	root := writeWindowManifest(t, 2, "system", `
[toolbar]
mode = "image"
image = "background.png"
image_width_dip = 48
image_height_dip = 20
[toolbar.button_defaults]
width_dip = 24
height_dip = 22
background = "background.png"
[toolbar.button_flow]
direction = "vertical"
x_dip = 3
y_dip = 4
gap_dip = 6
[toolbar.buttons.status]
image = "icon.png"
[toolbar.buttons.status.images]
en = "background.png"
unknown = "absent.png"
[toolbar.buttons.emoji]
x_dip = 32
y_dip = 2
width_dip = 25
height_dip = 25
[toolbar.buttons.extra]
image = "../ignored.png"
`, map[string][]byte{"background.png": image, "icon.png": testSkinPNG(t, 8, 8)})
	summary, err := Load(root, "window-test")
	if err != nil || summary.ToolbarImage == nil {
		t.Fatalf("summary=%#v err=%v", summary, err)
	}
	if !reflect.DeepEqual(summary.Notices, []string{
		"没有 toolbar.buttons.extra 这个按钮，已忽略",
		"toolbar.buttons.status.images 里的 unknown 不是这个按钮的状态，已忽略",
	}) {
		t.Fatalf("notices = %q", summary.Notices)
	}
	layout, valid := summary.ToolbarImage.CheckedLayout([][2]string{{"emoji", ""}, {"status", "en"}, {"fullwidth", "half"}})
	if !valid || len(layout.Buttons) != 3 || layout.WidthDip != 57 || layout.HeightDip != 54 {
		t.Fatalf("layout=%#v valid=%v", layout, valid)
	}
	status, fullwidth := layout.Buttons[1], layout.Buttons[2]
	if status.XDip != 3 || status.YDip != 4 || status.Image == nil || *status.Image != "background.png" ||
		fullwidth.XDip != 3 || fullwidth.YDip != 32 || fullwidth.Background == nil || *fullwidth.Background != "background.png" {
		t.Fatalf("status=%#v fullwidth=%#v", status, fullwidth)
	}
}

func TestLoadChecksInactiveToolbarFieldsWithoutOpeningAssets(t *testing.T) {
	value, err := loadWindowManifest(t, 2, "system", `
[toolbar]
image = "missing.png"
image_width_dip = 0
`)
	if err != nil || value.ToolbarImage != nil || !reflect.DeepEqual(value.Notices, []string{inactiveImageToolbarNotice}) {
		t.Fatalf("value=%#v err=%v", value, err)
	}

	for _, tc := range []struct{ field, reason string }{
		{"image = '../outside.png'", "invalid toolbar image"},
		{"button_defaults = { width_dip = 0 }", "invalid toolbar width_dip"},
		{"buttons = []", "invalid toolbar buttons"},
		{"button_flow = { direction = 'diagonal' }", "invalid toolbar button_flow direction"},
		{"buttons = { emoji = { images = {} } }", "toolbar button has no image states"},
		{"mode = 'image'\nimage = 'image.png'\nimage_width_dip = 20", "toolbar image mode needs image and positive dimensions"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			value, err := loadWindowManifest(t, 2, "system", "[toolbar]\n"+tc.field)
			if err == nil || err.Error() != tc.reason || value != nil {
				t.Fatalf("value=%#v err=%v, want %s", value, err, tc.reason)
			}
		})
	}
}

func TestLoadIncludesToolbarStateImagesInPackagePixelBudget(t *testing.T) {
	image := testSkinPNG(t, 2048, 2048)
	root := writeWindowManifest(t, 2, "system", `
[toolbar]
mode = "image"
image = "background.png"
image_width_dip = 46
image_height_dip = 24
[toolbar.buttons.status.images]
cn = "status.png"
`, map[string][]byte{"background.png": image, "status.png": image})
	if _, err := Load(root, "window-test"); err != errImageDimensions {
		t.Fatalf("err=%v", err)
	}
}
