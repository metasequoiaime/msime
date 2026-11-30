package catalog

import (
	"fmt"
	"reflect"
	"testing"

	"msime/core/base/sjson"
	"msime/core/theme"
)

func TestHostCatalogNormalizedColor(t *testing.T) {
	// rust: skin/theme/tests.rs::package_colours_normalize_to_hex
	for _, c := range []struct {
		input, want string
		ok          bool
	}{
		{"#abc", "#AABBCC", true},
		{"#e8a4", "#EE88AA44", true},
		{"#abcd", "#AABBCCDD", true},
		{"#a1b2c3", "#A1B2C3", true},
		{"#a1b2c3d4", "#A1B2C3D4", true},
		{"transparent", "#00000000", true},
		{"rgb(255, 0, 16)", "#FF0010", true},
		{"rgba(0,0,0,0.12)", "#0000001F", true},
		{"rgba(0,0,0,1.5)", "", false},
		{"rgb(256,0,0)", "", false},
		{"#12345", "", false},
		{"#1234567", "", false},
		{"#ggg", "", false},
		{"red", "", false},
		{"", "", false},
		// The parsing rules of Rust's u8 and f64 FromStr: a leading + is a sign, hexadecimal and digit separators are not numbers.
		{" RGB(+1, 2 ,3) ", "#010203", true},
		{"rgba(1,2,3,.5)", "#01020380", true},
		{"rgba(1,2,3,0x1p-1)", "", false},
		{"rgba(1,2,3,inf)", "", false},
		{"rgb(-0,0,0)", "", false},
		{"rgb(1_0,0,0)", "", false},
	} {
		got, ok := NormalizedColor(c.input)
		if got != c.want || ok != c.ok {
			t.Errorf("%q: %q %v", c.input, got, ok)
		}
	}
}

// hostCatalogTestSummary is a decoded package with what HostCandidateCatalog reads.
func hostCatalogTestSummary(id string) SkinSummary {
	return SkinSummary{
		SchemaVersion: 1, ID: id, Name: id + " name", Version: "1.0", Base: theme.Paper,
		Layouts: []string{"vertical"}, Themes: []string{"light"}, MinWidthDip: 10,
		DecorationAlign: DecorationAlignRight, DecorationMotion: DecorationMotionNone, DecorationMotionPeriodMs: 3000,
		Candidate: CandidateColors{Light: CandidatePalette{Surface: new("#fff"), Text: new("not a colour"), ShowSelectedBar: new(false)}, Dark: CandidatePalette{Surface: new("#000")}},
		Animation: SkinAnimation{Enter: SkinAnimationNone, Exit: SkinAnimationNone, Selection: SkinAnimationNone},
	}
}

func hostCatalogTestValue(t *testing.T, text string) map[string]any {
	t.Helper()
	var value map[string]any
	if err := sjson.Unmarshal([]byte(text), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func hostCatalogTestEqual(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		g, _ := sjson.Marshal(got)
		w, _ := sjson.Marshal(want)
		t.Fatalf("\n got %s\nwant %s", g, w)
	}
}

func TestHostCatalogEntryMembers(t *testing.T) {
	decorated := hostCatalogTestSummary("decorated")
	decorated.DecorationTopDip, decorated.DecorationWidthDip = 12, 80
	decorated.DecorationImage = new("images/band.png")
	decorated.DecorationAlign = DecorationAlignLeft
	decorated.CornerRadiusDip = new(6.0)
	decorated.ItemCornerRadiusDip = new(4.5)
	decorated.Background = &SkinBackground{Image: "bg.png", Fit: BackgroundFitContain, Opacity: 1}
	decorated.Toolbar.Light = ToolbarPalette{Background: new("#123"), Handle: new("#456"), Icon: new("bad")}
	decorated.Toolbar.Dark = ToolbarPalette{Background: new("#789")}
	decorated.ResolvedLayout = &ResolvedSkinLayout{CornerRadiusDip: 8, ExpandRows: 2, Geometry: SkinGeometry{Padding: &SkinLength{Value: 1.5, Em: true}}}
	skins := &SkinCatalog{Packages: []SkinSummary{decorated}}

	published, err := HostCandidateCatalog(skins, "/skins/", nil)
	if err != nil {
		t.Fatal(err)
	}
	// Only the declared light mode is published, the dark toolbar too is left out; the unreadable colours are dropped and the handle is never published; the root keeps its trailing separator as Path::join keeps it.
	hostCatalogTestEqual(t, published, hostCatalogTestValue(t, `{"packages":[{
		"id": "decorated", "title": "decorated name", "base": "paper", "layouts": ["vertical"],
		"resolvedLayout": {"cornerRadiusDip": 8.0, "borderWidthDip": 0.0, "itemCornerRadiusDip": 0.0, "pageArrows": false, "fitContent": false, "expandPanel": false, "expandRows": 2, "geometry": {"padding": {"value": 1.5, "em": true}}, "horizontal": {}, "vertical": {}},
		"candidate": {"light": {"surface": "#FFFFFF", "show_selected_bar": false}},
		"decoration_top_dip": 12.0, "decoration_width_dip": 80.0, "decoration_image": "/skins/decorated/images/band.png", "decoration_align": "left",
		"corner_radius_dip": 6.0, "item_corner_radius_dip": 4.5,
		"background_image": "/skins/decorated/bg.png", "background_fit": "contain", "background_opacity": 1.0,
		"toolbar": {"light": {"background": "#112233"}}
	}]}`))

	// A relative root publishes no image path, and no directory either.
	skins.Packages[0].Canvas = true
	relative, err := HostCandidateCatalog(skins, "skins", nil)
	if err != nil {
		t.Fatal(err)
	}
	entry := relative["packages"].([]any)[0].(map[string]any)
	for _, key := range []string{"decoration_image", "decoration_top_dip", "background_image", "background_fit"} {
		if _, has := entry[key]; has {
			t.Errorf("%s published for a relative root", key)
		}
	}
	if _, has := relative["directory"]; has {
		t.Error("directory published for a relative root")
	}
	absolute, err := HostCandidateCatalog(skins, "/skins", nil)
	if err != nil {
		t.Fatal(err)
	}
	if absolute["directory"] != "/skins" {
		t.Errorf("%v", absolute["directory"])
	}
}

func TestHostCatalogSelectedPackagesBeyondTheLimitTakeTheLastPlaces(t *testing.T) {
	skins := &SkinCatalog{}
	for index := range HostCatalogMaxPackages + 5 {
		skins.Packages = append(skins.Packages, hostCatalogTestSummary(fmt.Sprintf("skin%02d", index)))
	}
	published, err := HostCandidateCatalog(skins, "/skins", []string{"skin36", "skin03", "skin34"})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, entry := range published["packages"].([]any) {
		ids = append(ids, entry.(map[string]any)["id"].(string))
	}
	var want []string
	for index := range 30 {
		want = append(want, fmt.Sprintf("skin%02d", index))
	}
	want = append(want, "skin34", "skin36")
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("%v", ids)
	}
	if _, has := published["directory"]; has {
		t.Error("directory published without a canvas or overlay package")
	}
}

func TestHostCatalogTypesDecodeTheSerdeForm(t *testing.T) {
	var skins SkinCatalog
	data := []byte(`{"packages":[{"schemaVersion":2,"id":"a","name":"A","version":"1","base":"system","author":null,"description":null,"layouts":["horizontal"],"themes":["dark"],"minWidthDip":0.0,"canvas":true,"cornerRadiusDip":null,"resolvedLayout":null,"decorationTopDip":0.0,"decorationWidthDip":0.0,"decorationImage":null,"decorationAlign":"center","decorationMotion":"sway","decorationMotionPeriodMs":1200,"decorationFrames":0,"background":null,"toolbar":{"cornerRadiusDip":null,"dark":{"background":null,"border":null,"handle":null,"divider":null,"icon":null,"hover":null},"light":{"background":null,"border":null,"handle":null,"divider":null,"icon":null,"hover":null}},"toolbarImage":{"image":"t.png","imageWidthDip":10.0,"imageHeightDip":5.0,"buttonDefaults":{"widthDip":null,"heightDip":null,"iconSizeDip":null,"background":null},"buttonFlow":null,"buttons":{"close":{"visible":true,"xDip":null,"yDip":null,"widthDip":3.0,"heightDip":null,"iconSizeDip":null,"background":null,"image":null,"images":{}}}},"toolbarStylesheet":null,"preview":null,"candidate":{"dark":{"accent":null,"selected":null,"hover":null,"surface":null,"border":null,"text":null,"number":null,"translation":null,"showSelectedBar":true},"light":{"accent":null,"selected":null,"hover":null,"surface":null,"border":null,"text":null,"number":null,"translation":null,"showSelectedBar":null}},"animation":{"enter":"fade_scale","exit":"fade","selection":"spring","durationMs":180,"staggerMs":14,"declared":{"enter":true,"exit":false,"selection":false}},"license":null}],"issues":[{"folder":"b","reason":"invalid skin id"}]}`)
	if err := sjson.Unmarshal(data, &skins); err != nil {
		t.Fatal(err)
	}
	p := skins.Packages[0]
	if !p.Canvas || p.Base != theme.System || p.DecorationAlign != DecorationAlignCenter || p.DecorationMotion != DecorationMotionSway || p.Animation.Enter != SkinAnimationFadeScale || !*p.Candidate.Dark.ShowSelectedBar || p.ToolbarImage.Buttons["close"].Look.WidthDip == nil || skins.Issues[0].Reason != "invalid skin id" {
		t.Fatalf("%+v %+v", skins, p.ToolbarImage)
	}
	// Written back, the struct gives the same members (serde_json's Value sorts them, so both sides are compared as values).
	written, err := sjson.Marshal(&skins)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := sjson.Unmarshal(written, &got); err != nil {
		t.Fatal(err)
	}
	if err := sjson.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	// resolvedLayout null is the one member serde would have left out (skip_serializing_if = "Option::is_none").
	delete(want.(map[string]any)["packages"].([]any)[0].(map[string]any), "resolvedLayout")
	hostCatalogTestEqual(t, got, want)

	var bad SkinSummary
	if err := sjson.Unmarshal([]byte(`{"decorationAlign":"middle"}`), &bad); err == nil {
		t.Fatal("an unknown variant was read")
	}
}
