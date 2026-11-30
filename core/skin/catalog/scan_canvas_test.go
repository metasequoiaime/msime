package catalog

import (
	"reflect"
	"strings"
	"testing"
)

func TestLoadReadsCanvasTexturesAndBothPalettes(t *testing.T) {
	dark := testSkinPNG(t, 2048, 2048)
	root := writeWindowManifest(t, 2, "canvas", `
[candidate_window.border_image]
source = "panel.PNG"
light_source = "light.png"
slice_dip = [10, 20.5]
stretch_dip = [4, 5, 6, 7]
width_dip = [30]
fill = false
[[candidate_window.decorations]]
image = "panel.PNG"
width_dip = 48
height_dip = 52
[[candidate_window.decorations]]
image = "light.png"
anchor = "top-left"
offset_x_dip = -40
offset_y_dip = 12
width_dip = 1
height_dip = 3
z_index = -1000
[candidate.light]
text = "#F5ECFF"
number = "#F5ECFF"
accent = "#FF00AA"
[candidate.light.menu]
text = "#112233"
`, map[string][]byte{"panel.PNG": dark, "light.png": testSkinPNG(t, 8, 8)})
	value, err := Load(root, "window-test")
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	light := "light.png"
	stretch, width := []float64{4, 5, 6, 7}, []float64{30}
	border := SkinBorderImage{Source: "panel.PNG", LightSource: &light, SliceDip: []float64{10, 20.5}, StretchDip: &stretch, WidthDip: &width}
	decorations := []SkinFreeDecoration{
		{Image: "panel.PNG", Anchor: "right", WidthDip: 48, HeightDip: 52, ZIndex: 2},
		{Image: light, Anchor: "top-left", OffsetXDip: -40, OffsetYDip: 12, WidthDip: 1, HeightDip: 3, ZIndex: -1000},
	}
	if !reflect.DeepEqual(value.BorderImage, &border) || !reflect.DeepEqual(value.Decorations, decorations) ||
		!reflect.DeepEqual(value.Notices, []string{canvasRendererNotice}) {
		t.Fatalf("textures=%#v decorations=%#v notices=%q", value.BorderImage, value.Decorations, value.Notices)
	}
	if value.PanelCandidate == nil {
		t.Fatal("missing panel palette")
	}
	fallback, panel := value.Candidate.Light, value.PanelCandidate.Light
	for _, check := range []struct {
		slot *string
		want string
	}{
		{fallback.Text, "#1A1A1A"}, {fallback.Surface, "#FFFFFF"}, {fallback.Number, "#1A1A1A99"},
		{fallback.Accent, "#FF00AA"}, {fallback.Menu.Text, "#112233"}, {fallback.Menu.Background, "#FFFFFF"},
		{panel.Text, "#F5ECFF"}, {panel.Number, "#F5ECFF"}, {panel.Surface, "#FFFFFF"},
		{panel.Accent, "#FF00AA"}, {panel.Menu.Text, "#112233"}, {panel.Menu.Background, "#FFFFFF"},
	} {
		if check.slot == nil || *check.slot != check.want {
			t.Fatalf("palette slot=%v, want %s", check.slot, check.want)
		}
	}
	if fallback.Menu == panel.Menu {
		t.Fatal("panel and fallback palettes share a menu")
	}
}

func TestLoadChecksCanvasTextureReferencesAndBounds(t *testing.T) {
	for _, tc := range []struct{ name, window, reason string }{
		{"source", "border_image = { source = 'photo.jpg', slice_dip = [3] }", "invalid border_image source"},
		{"light source", "border_image = { source = 'image.png', light_source = '../image.png', slice_dip = [3] }", "invalid border_image light_source"},
		{"box length", "border_image = { source = 'image.png', slice_dip = [1, 2, 3] }", "invalid slice_dip"},
		{"box range", "border_image = { source = 'image.png', slice_dip = [3], width_dip = [501] }", "invalid width_dip"},
		{"decorations type", "decorations = {}", "invalid decorations"},
		{"anchor", "decorations = [{ image = 'image.png', anchor = 'elsewhere', width_dip = 1, height_dip = 3 }]", "invalid decoration anchor"},
		{"zero size", "decorations = [{ image = 'image.png', width_dip = 0, height_dip = 3 }]", "invalid decoration width_dip"},
		{"missing size", "decorations = [{ image = 'image.png', width_dip = 1 }]", "missing decoration height_dip"},
		{"offset", "decorations = [{ image = 'image.png', width_dip = 1, height_dip = 3, offset_y_dip = 2001 }]", "invalid decoration offset_y_dip"},
		{"z index", "decorations = [{ image = 'image.png', width_dip = 1, height_dip = 3, z_index = 2.5 }]", "invalid decoration z_index"},
		{"count", strings.Repeat("[[candidate_window.decorations]]\nimage = 'image.png'\nwidth_dip = 1\nheight_dip = 1\n", 33), "too many decorations"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := writeWindowManifest(t, 2, "canvas", tc.window, map[string][]byte{"image.png": testSkinPNG(t, 1, 1), "photo.jpg": []byte("测试资源")})
			if value, err := Load(root, "window-test"); value != nil || err == nil || err.Error() != tc.reason {
				t.Fatalf("value=%#v err=%v, want %s", value, err, tc.reason)
			}
		})
	}
}

func TestLoadIncludesFreeDecorationsInCanvasPixelBudget(t *testing.T) {
	image := testSkinPNG(t, 2048, 2048)
	root := writeWindowManifest(t, 2, "canvas", `
border_image = { source = "panel.png", slice_dip = [4] }
decorations = [{ image = "pendant.png", width_dip = 200, height_dip = 200 }]
`, map[string][]byte{"panel.png": image, "pendant.png": image})
	if _, err := Load(root, "window-test"); err != errImageDimensions {
		t.Fatalf("err=%v", err)
	}
}
