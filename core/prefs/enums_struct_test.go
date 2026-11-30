package prefs

import (
	"encoding/base64"
	"math"
	"reflect"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/theme"
)

func enumsTestMarshal(t *testing.T, value any) string {
	t.Helper()
	written, err := sjson.Marshal(value)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	return string(written)
}

func enumsTestUnmarshal[T any](t *testing.T, document string, start T) T {
	t.Helper()
	value := start
	if err := sjson.Unmarshal([]byte(document), &value); err != nil {
		t.Fatalf("Unmarshal(%s): %v", document, err)
	}
	return value
}

func enumsTestPointer[T any](v T) *T { return &v }

func TestEnumsTouchOneHandedSidePanel(t *testing.T) {
	for _, row := range []struct {
		wire    string
		panel   TouchOneHandedSidePanel
		unknown bool
	}{
		{"off", TouchOneHandedSidePanelOff, false},
		{"number_pad", TouchOneHandedSidePanelNumberPad, false},
		{"text_edit", TouchOneHandedSidePanelFromWire("text_edit"), true},
		{"", TouchOneHandedSidePanelFromWire(""), true},
	} {
		got := enumsTestUnmarshal(t, `"`+row.wire+`"`, TouchOneHandedSidePanelNumberPad)
		if got != row.panel || got.IsUnknown() != row.unknown || got.String() != row.wire {
			t.Fatalf("%q reads as %#v", row.wire, got)
		}
		if written := enumsTestMarshal(t, got); written != `"`+row.wire+`"` {
			t.Fatalf("%q writes back as %s", row.wire, written)
		}
	}
	var zero TouchOneHandedSidePanel
	if !zero.IsZero() || zero != TouchOneHandedSidePanelOff || TouchOneHandedSidePanelFromWire("").IsZero() {
		t.Fatal("only Off is the default")
	}
	type holder struct {
		Panel TouchOneHandedSidePanel `json:"panel,omitzero"`
	}
	if written := enumsTestMarshal(t, holder{}); written != `{}` {
		t.Fatalf("the default is written: %s", written)
	}
	if written := enumsTestMarshal(t, holder{TouchOneHandedSidePanelFromWire("text_edit")}); written != `{"panel":"text_edit"}` {
		t.Fatalf("an unknown panel writes %s", written)
	}
	for _, document := range []string{`1`, `null`, `{"off":null}`, `["off"]`} {
		var panel TouchOneHandedSidePanel
		if err := sjson.Unmarshal([]byte(document), &panel); err == nil {
			t.Fatalf("%s reads", document)
		}
	}
}

func TestEnumsTextEditButtonOrder(t *testing.T) {
	full := `["copy","paste","select_all","cut","space","number_pad","delete","select_line"]`
	if written := enumsTestMarshal(t, DefaultTextEditButtonOrder()); written != full {
		t.Fatalf("default writes %s", written)
	}
	for _, row := range []struct{ document, want string }{
		{full, full},
		{`[]`, full},
		// The seven actions before select_line was added.
		{`["delete","cut","copy","paste","select_all","space","number_pad"]`, `["delete","cut","copy","paste","select_all","space","number_pad","select_line"]`},
		// Unknown names, repeats and elements that are not an action are dropped; serde_json's enum form is an action.
		{`["paste","newer",5,null,"paste",{"cut":null},{"copy":1},["copy"]]`, `["paste","cut","copy","select_all","space","number_pad","delete","select_line"]`},
	} {
		got := enumsTestUnmarshal(t, row.document, TextEditButtonOrder{TextEditDelete})
		if written := enumsTestMarshal(t, got); written != row.want {
			t.Fatalf("%s reads as %s, want %s", row.document, written, row.want)
		}
	}
	for _, document := range []string{`null`, `"copy"`, `{}`} {
		var order TextEditButtonOrder
		if err := sjson.Unmarshal([]byte(document), &order); err == nil {
			t.Fatalf("%s reads", document)
		}
	}
}

func TestEnumsTextTrackpadPreferences(t *testing.T) {
	defaults := DefaultTextTrackpadPreferences()
	want := `{"enabled":false,"hold_to_open":false,"horizontal_dp":12,"vertical_dp":28,"tap_selection":true,"haptics":true,"trail":true,"magnifier":true}`
	if written := enumsTestMarshal(t, defaults); written != want {
		t.Fatalf("default writes %s", written)
	}
	changed := TextTrackpadPreferences{HorizontalDp: 40}
	if got := enumsTestUnmarshal(t, `{}`, changed); got != defaults {
		t.Fatalf("{} reads as %+v", got)
	}
	got := enumsTestUnmarshal(t, `{"enabled":true,"vertical_dp":9,"unknown":1}`, changed)
	expected := defaults
	expected.Enabled = true
	expected.VerticalDp = 9
	if got != expected {
		t.Fatalf("partial document reads as %+v", got)
	}
	for _, document := range []string{`{"horizontal_dp":-1}`, `{"horizontal_dp":65536}`, `{"enabled":null}`, `null`} {
		var value TextTrackpadPreferences
		if err := sjson.Unmarshal([]byte(document), &value); err == nil {
			t.Fatalf("%s reads", document)
		}
	}
	if !defaults.Validate() {
		t.Fatal("default does not validate")
	}
	for _, row := range []struct {
		horizontal, vertical uint16
		ok                   bool
	}{{4, 8, true}, {48, 96, true}, {3, 28, false}, {49, 28, false}, {12, 7, false}, {12, 97, false}} {
		value := defaults
		value.HorizontalDp, value.VerticalDp = row.horizontal, row.vertical
		if value.Validate() != row.ok {
			t.Fatalf("%d %d", row.horizontal, row.vertical)
		}
	}
}

const enumsTestDefaultSkinDesign = `{"background":15266027,"keyBackground":16777215,"keyForeground":1516829,"accent":1596487,"actionBackground":1596487,"cornerRadius":8.0,"borderWidth":0.0,"shadow":0.0,"pattern":0,"monospaced":false,"keyShape":null,"keyMaterial":null,"keyOpacity":null,"gradientEnd":null,"gradientHorizontal":null,"patternOpacity":null,"customBorderColor":null,"photo":null,"photoShade":null,"photoPosition":null}`

func TestEnumsTouchKeyboardSkinDesignWireForm(t *testing.T) {
	if written := enumsTestMarshal(t, DefaultTouchKeyboardSkinDesign()); written != enumsTestDefaultSkinDesign {
		t.Fatalf("default writes %s", written)
	}
	mint := `{"background":14217444,"keyBackground":16449529,"keyForeground":1522992,"accent":2382403,"actionBackground":2382403,"cornerRadius":14.0,"borderWidth":0.5,"shadow":0.08,"pattern":0,"monospaced":false,"keyShape":null,"keyMaterial":null,"keyOpacity":null,"gradientEnd":15660765,"gradientHorizontal":null,"patternOpacity":null,"customBorderColor":11983045,"photo":null,"photoShade":null,"photoPosition":null}`
	if written := enumsTestMarshal(t, MintMorningTouchKeyboardSkinDesign()); written != mint {
		t.Fatalf("mint morning writes %s", written)
	}
	if !MintMorningTouchKeyboardSkinDesign().Validate() || !DefaultTouchKeyboardSkinDesign().Validate() {
		t.Fatal("built-in designs do not validate")
	}
	full := `{"background":1,"keyBackground":2,"keyForeground":3,"accent":4,"actionBackground":5,"cornerRadius":1.5,"borderWidth":1.0,"shadow":0.2,"pattern":3,"monospaced":true,"keyShape":"pebble","keyMaterial":"glass","keyOpacity":0.5,"gradientEnd":6,"gradientHorizontal":true,"patternOpacity":0.25,"customBorderColor":7,"photo":"/9j/","photoShade":0.75,"photoPosition":1.0}`
	got := enumsTestUnmarshal(t, full, MintMorningTouchKeyboardSkinDesign())
	if written := enumsTestMarshal(t, got); written != full {
		t.Fatalf("round trip writes %s", written)
	}
	if *got.KeyShape != TouchSkinKeyPebble || *got.KeyMaterial != TouchSkinKeyGlass || !*got.GradientHorizontal {
		t.Fatalf("%+v", got)
	}
	// #[serde(default)]: missing members are the struct's default, not what the value held.
	partial := enumsTestUnmarshal(t, `{"cornerRadius":3,"keyShape":"capsule","photo":null}`, MintMorningTouchKeyboardSkinDesign())
	expected := DefaultTouchKeyboardSkinDesign()
	expected.CornerRadius = 3
	expected.KeyShape = enumsTestPointer(TouchSkinKeyCapsule)
	if !reflect.DeepEqual(partial, expected) {
		t.Fatalf("partial reads as %+v", partial)
	}
	for _, document := range []string{`{"background":-1}`, `{"background":4294967296}`, `{"pattern":256}`, `{"keyShape":"square"}`, `{"cornerRadius":null}`, `{"monospaced":0}`, `[]`} {
		var design TouchKeyboardSkinDesign
		if err := sjson.Unmarshal([]byte(document), &design); err == nil {
			t.Fatalf("%s reads", document)
		}
	}
	pretty, err := sjson.MarshalPretty(DefaultTouchKeyboardSkinDesign())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(pretty), "{\n  \"background\": 15266027,\n  \"keyBackground\": 16777215,") || !strings.HasSuffix(string(pretty), "\n  \"photoPosition\": null\n}") {
		t.Fatalf("pretty form %s", pretty)
	}
}

func enumsTestPhoto(prefix string, size int) *string {
	image := make([]byte, size)
	copy(image, prefix)
	encoded := base64.StdEncoding.EncodeToString(image)
	return &encoded
}

func TestEnumsTouchKeyboardSkinDesignValidate(t *testing.T) {
	webp := "RIFF\x00\x00\x00\x00WEBP"
	for _, row := range []struct {
		name   string
		mutate func(*TouchKeyboardSkinDesign)
		ok     bool
	}{
		{"default", func(*TouchKeyboardSkinDesign) {}, true},
		{"colour past 24 bits", func(d *TouchKeyboardSkinDesign) { d.Accent = 0x1000000 }, false},
		{"gradient past 24 bits", func(d *TouchKeyboardSkinDesign) { d.GradientEnd = enumsTestPointer(uint32(0x1000000)) }, false},
		{"border past 24 bits", func(d *TouchKeyboardSkinDesign) { d.CustomBorderColor = enumsTestPointer(uint32(0xFFFFFFFF)) }, false},
		{"corner radius 20", func(d *TouchKeyboardSkinDesign) { d.CornerRadius = 20 }, true},
		{"corner radius over 20", func(d *TouchKeyboardSkinDesign) { d.CornerRadius = 20.01 }, false},
		{"corner radius negative", func(d *TouchKeyboardSkinDesign) { d.CornerRadius = -0.1 }, false},
		{"corner radius NaN", func(d *TouchKeyboardSkinDesign) { d.CornerRadius = math.NaN() }, false},
		{"border width over 2", func(d *TouchKeyboardSkinDesign) { d.BorderWidth = 2.5 }, false},
		{"shadow 0.4", func(d *TouchKeyboardSkinDesign) { d.Shadow = 0.4 }, true},
		{"shadow infinite", func(d *TouchKeyboardSkinDesign) { d.Shadow = math.Inf(1) }, false},
		{"pattern 4", func(d *TouchKeyboardSkinDesign) { d.Pattern = 4 }, false},
		{"key opacity 0.25", func(d *TouchKeyboardSkinDesign) { d.KeyOpacity = enumsTestPointer(0.25) }, true},
		{"key opacity under 0.25", func(d *TouchKeyboardSkinDesign) { d.KeyOpacity = enumsTestPointer(0.2) }, false},
		{"pattern opacity over 0.5", func(d *TouchKeyboardSkinDesign) { d.PatternOpacity = enumsTestPointer(0.6) }, false},
		{"photo shade over 0.8", func(d *TouchKeyboardSkinDesign) { d.PhotoShade = enumsTestPointer(0.81) }, false},
		{"photo position NaN", func(d *TouchKeyboardSkinDesign) { d.PhotoPosition = enumsTestPointer(math.NaN()) }, false},
		{"jpeg photo", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPhoto("\xFF\xD8\xFF", 16) }, true},
		{"png photo", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPhoto("\x89PNG\r\n\x1A\n", 16) }, true},
		{"gif87 photo", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPhoto("GIF87a", 16) }, true},
		{"gif89 photo", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPhoto("GIF89a", 16) }, true},
		{"webp photo", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPhoto(webp, 12) }, true},
		{"short webp photo", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPhoto("RIFF", 11) }, false},
		{"bmp photo", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPhoto("BM", 16) }, false},
		{"empty photo", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPointer("") }, false},
		{"photo of 512000 bytes", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPhoto("\xFF\xD8\xFF", 512_000) }, true},
		{"photo of 512001 bytes", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPhoto("\xFF\xD8\xFF", 512_001) }, false},
		{"photo not base64", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPointer("/9j/!!!!") }, false},
		{"photo without padding", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPointer("/9j/AA") }, false},
		{"photo with trailing bits", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPointer("/9j/AB==") }, false},
		{"photo with a line break", func(d *TouchKeyboardSkinDesign) { d.Photo = enumsTestPointer("/9j/\nAA==") }, false},
		{"photo text too long", func(d *TouchKeyboardSkinDesign) {
			d.Photo = enumsTestPointer("/9j/" + strings.Repeat("A", enumsSkinPhotoMaxBase64Bytes-4+1))
		}, false},
	} {
		design := DefaultTouchKeyboardSkinDesign()
		row.mutate(&design)
		if design.Validate() != row.ok {
			t.Errorf("%s: Validate = %v", row.name, !row.ok)
		}
	}
}

func TestEnumsTouchKeyboardSkinDesignNormalized(t *testing.T) {
	design := DefaultTouchKeyboardSkinDesign()
	design.Background = 0xFF123456
	design.CornerRadius = math.Inf(1)
	design.BorderWidth = math.Copysign(0, -1)
	design.Shadow = 9
	design.Pattern = 9
	design.KeyOpacity = enumsTestPointer(math.NaN())
	design.GradientEnd = enumsTestPointer(uint32(0xAB000001))
	design.PatternOpacity = enumsTestPointer(-1.0)
	design.PhotoShade = enumsTestPointer(math.Inf(-1))
	design.PhotoPosition = enumsTestPointer(0.3)
	design.Photo = enumsTestPointer("not a photo")
	got := design.Normalized()
	if got.Background != 0x123456 || got.CornerRadius != 8 || got.Shadow != 0.4 || got.Pattern != 0 {
		t.Fatalf("%+v", got)
	}
	if got.BorderWidth != 0 || !math.Signbit(got.BorderWidth) {
		t.Fatal("f64::clamp keeps -0.0")
	}
	if *got.KeyOpacity != 1 || *got.GradientEnd != 1 || *got.PatternOpacity != 0 || *got.PhotoShade != 0.25 || *got.PhotoPosition != 0.3 {
		t.Fatalf("%+v", got)
	}
	if got.Photo != nil {
		t.Fatal("an invalid photo survives")
	}
	valid := MintMorningTouchKeyboardSkinDesign()
	valid.Photo = enumsTestPhoto("GIF89a", 8)
	if normalized := valid.Normalized(); !reflect.DeepEqual(normalized, valid) {
		t.Fatalf("a valid design changes: %+v", normalized)
	}
	if !math.IsNaN(*design.KeyOpacity) || *design.GradientEnd != 0xAB000001 {
		t.Fatal("Normalized changed its receiver's pointees")
	}
}

func TestEnumsCustomThemeWireForm(t *testing.T) {
	if written := enumsTestMarshal(t, CustomTheme{}); written != `{}` {
		t.Fatalf("default writes %s", written)
	}
	full := CustomTheme{
		Base:              theme.Night,
		CandidateSkin:     enumsTestPointer("paper-skin"),
		CandidateSkinDark: enumsTestPointer("night-skin"),
		CandidateColors: CustomCandidateColors{
			Text:         enumsTestPointer("#111111"),
			Number:       enumsTestPointer("#222222"),
			Accent:       enumsTestPointer("#333333"),
			Selected:     enumsTestPointer("#444444"),
			SelectedText: enumsTestPointer("#555555"),
			Hover:        enumsTestPointer("#666666"),
			Surface:      enumsTestPointer("#777777"),
			Border:       enumsTestPointer("#888888"),
		},
		Keyboard: enumsTestPointer(DefaultTouchKeyboardSkinDesign()),
	}
	want := `{"base":"night","candidate_skin":"paper-skin","candidate_skin_dark":"night-skin","candidate_colors":{"text":"#111111","number":"#222222","accent":"#333333","selected":"#444444","selected_text":"#555555","hover":"#666666","surface":"#777777","border":"#888888"},"keyboard":` + enumsTestDefaultSkinDesign + `}`
	if written := enumsTestMarshal(t, full); written != want {
		t.Fatalf("full theme writes %s", written)
	}
	if got := enumsTestUnmarshal(t, want, CustomTheme{}); !reflect.DeepEqual(got, full) {
		t.Fatalf("round trip %+v", got)
	}
	if err := full.Validate(); err != nil {
		t.Fatal(err)
	}
	onlySelected := CustomTheme{CandidateColors: CustomCandidateColors{Selected: enumsTestPointer("#ABCDEF")}}
	if written := enumsTestMarshal(t, onlySelected); written != `{"candidate_colors":{"selected":"#ABCDEF"}}` {
		t.Fatalf("writes %s", written)
	}
	// #[serde(default)] and null for an Option.
	got := enumsTestUnmarshal(t, `{"candidate_skin":null,"candidate_colors":{},"keyboard":null,"newer":1}`, full)
	if !reflect.DeepEqual(got, CustomTheme{}) {
		t.Fatalf("%+v", got)
	}
	got = enumsTestUnmarshal(t, `{"candidate_colors":{"hover":"#010203"}}`, full)
	if !reflect.DeepEqual(got, CustomTheme{CandidateColors: CustomCandidateColors{Hover: enumsTestPointer("#010203")}}) {
		t.Fatalf("%+v", got)
	}
	for _, document := range []string{`{"base":"mystery"}`, `{"base":null}`, `{"candidate_colors":null}`, `{"candidate_skin":1}`, `null`} {
		var value CustomTheme
		if err := sjson.Unmarshal([]byte(document), &value); err == nil {
			t.Fatalf("%s reads", document)
		}
	}
}

func TestEnumsCustomThemeValidate(t *testing.T) {
	for _, row := range []struct {
		name  string
		theme CustomTheme
		err   error
	}{
		{"default", CustomTheme{}, nil},
		{"built-in base", CustomTheme{Base: theme.Paper}, nil},
		{"native base", CustomTheme{Base: theme.Native}, CustomThemeInvalidBase},
		{"custom base", CustomTheme{Base: theme.Custom}, CustomThemeInvalidBase},
		{"invalid keyboard", CustomTheme{Keyboard: &TouchKeyboardSkinDesign{Pattern: 9}}, CustomThemeInvalidKeyboardDesign},
		{"short text colour", CustomTheme{CandidateColors: CustomCandidateColors{Text: enumsTestPointer("#123")}}, CustomThemeInvalidCandidateTextColor},
		{"number colour", CustomTheme{CandidateColors: CustomCandidateColors{Number: enumsTestPointer("red")}}, CustomThemeInvalidCandidateNumberColor},
		{"accent colour", CustomTheme{CandidateColors: CustomCandidateColors{Accent: enumsTestPointer("")}}, CustomThemeInvalidCandidateAccentColor},
		{"selected colour", CustomTheme{CandidateColors: CustomCandidateColors{Selected: enumsTestPointer("#GG0000")}}, CustomThemeInvalidCandidateSelectedColor},
		{"selected text colour", CustomTheme{CandidateColors: CustomCandidateColors{SelectedText: enumsTestPointer("#12345678")}}, CustomThemeInvalidCandidateSelectedTextColor},
		{"hover colour", CustomTheme{CandidateColors: CustomCandidateColors{Hover: enumsTestPointer(" #123456")}}, CustomThemeInvalidCandidateHoverColor},
		{"surface colour", CustomTheme{CandidateColors: CustomCandidateColors{Surface: enumsTestPointer("123456")}}, CustomThemeInvalidCandidateSurfaceColor},
		{"border colour", CustomTheme{CandidateColors: CustomCandidateColors{Border: enumsTestPointer("#1234567")}}, CustomThemeInvalidCandidateBorderColor},
		{"lower-case colour", CustomTheme{CandidateColors: CustomCandidateColors{Border: enumsTestPointer("#abcdef")}}, nil},
		{"global theme as skin", CustomTheme{CandidateSkin: enumsTestPointer("night")}, CustomThemeInvalidCandidateSkin},
		{"native as skin", CustomTheme{CandidateSkin: enumsTestPointer("native")}, nil},
		{"bad dark skin", CustomTheme{CandidateSkinDark: enumsTestPointer("../x")}, CustomThemeInvalidCandidateSkin},
		{"base before colours", CustomTheme{Base: theme.Custom, CandidateColors: CustomCandidateColors{Text: enumsTestPointer("x")}}, CustomThemeInvalidBase},
		{"text before border", CustomTheme{CandidateColors: CustomCandidateColors{Text: enumsTestPointer("x"), Border: enumsTestPointer("x")}}, CustomThemeInvalidCandidateTextColor},
	} {
		if err := row.theme.Validate(); err != row.err {
			t.Errorf("%s: %v, want %v", row.name, err, row.err)
		}
	}
	if CustomThemeInvalidBase.Error() != "InvalidCustomThemeBase" || CustomThemeInvalidKeyboardDesign.Error() != "InvalidTouchKeyboardSkinDesign" || CustomThemeInvalidCandidateSkin.Error() != "InvalidCandidateSkin" {
		t.Fatal("Rust variant names")
	}
}

func TestEnumsCustomThemeCandidateSkinFor(t *testing.T) {
	both := CustomTheme{CandidateSkin: enumsTestPointer("light"), CandidateSkinDark: enumsTestPointer("dark")}
	if skin, ok := both.CandidateSkinFor(true); !ok || skin != "dark" {
		t.Fatal("dark")
	}
	if skin, ok := both.CandidateSkinFor(false); !ok || skin != "light" {
		t.Fatal("light")
	}
	onlyLight := CustomTheme{CandidateSkin: enumsTestPointer("light")}
	if skin, ok := onlyLight.CandidateSkinFor(true); !ok || skin != "light" {
		t.Fatal("dark falls back to the light skin")
	}
	onlyDark := CustomTheme{CandidateSkinDark: enumsTestPointer("dark")}
	if _, ok := onlyDark.CandidateSkinFor(false); ok {
		t.Fatal("light never takes the dark skin")
	}
	if _, ok := (CustomTheme{}).CandidateSkinFor(true); ok {
		t.Fatal("no skin")
	}
}

func TestEnumsValidAndroidKeyboardSkinChoice(t *testing.T) {
	for _, row := range []struct {
		value string
		ok    bool
	}{
		{"theme:system", true},
		{"theme:night", true},
		{"theme:custom", true},
		{"theme:native", false},
		{"theme:", false},
		{"theme:Night", false},
		{"design:a", true},
		{"design:" + strings.Repeat("x", 128), true},
		{"design:" + strings.Repeat("x", 129), false},
		{"design:" + strings.Repeat("设", 42), true},
		{"design:" + strings.Repeat("设", 43), false},
		{"design:", false},
		{"design:a\tb", false},
		{"design:a\u0085b", false},
		{"design:a b", true},
		{"night", false},
		{"", false},
	} {
		if ValidAndroidKeyboardSkinChoice(row.value) != row.ok {
			t.Errorf("%q: %v", row.value, !row.ok)
		}
	}
}

// The three tests of preferences/candidate_color.rs, ported as the specification of SelectedTextUpdateFor (that file is outside the test-port inventory).
func TestEnumsSelectedTextUpdate(t *testing.T) {
	for _, current := range theme.All {
		// selecting_a_colour_preserves_the_previous_theme_as_base_and_resets_both_skin_slots
		update, err := SelectedTextUpdateFor(current, enumsTestPointer("#7b3fbf"))
		if err != nil {
			t.Fatal(err)
		}
		if update.SelectedText == nil || *update.SelectedText != "#7B3FBF" || update.GlobalTheme == nil || *update.GlobalTheme != theme.Custom {
			t.Fatalf("%v: %+v", current, update)
		}
		if update.ResetSkins != (current != theme.Custom) {
			t.Fatalf("%v: reset %v", current, update.ResetSkins)
		}
		switch current {
		case theme.Custom:
			if update.Base != nil {
				t.Fatalf("custom keeps its base: %v", *update.Base)
			}
		case theme.Native:
			if update.Base == nil || *update.Base != theme.System {
				t.Fatal("native becomes system")
			}
		default:
			if update.Base == nil || *update.Base != current {
				t.Fatalf("%v: base", current)
			}
		}
		// clearing_only_removes_the_picked_colour
		cleared, err := SelectedTextUpdateFor(current, nil)
		if err != nil {
			t.Fatal(err)
		}
		if cleared != (SelectedTextUpdate{}) {
			t.Fatalf("%v: %+v", current, cleared)
		}
	}
	// invalid_colours_are_rejected_before_a_patch_is_returned
	for _, invalid := range []string{"", "red", "#12345", "#12345678", "#GG0000", " #123456"} {
		if _, err := SelectedTextUpdateFor(theme.Night, &invalid); err != CustomThemeInvalidCandidateSelectedTextColor {
			t.Fatalf("%q: %v", invalid, err)
		}
	}
	update, _ := SelectedTextUpdateFor(theme.Native, enumsTestPointer("#abcdef"))
	if written := enumsTestMarshal(t, update); written != `{"selected_text":"#ABCDEF","global_theme":"custom","base":"system","reset_skins":true}` {
		t.Fatalf("writes %s", written)
	}
	if written := enumsTestMarshal(t, SelectedTextUpdate{}); written != `{"selected_text":null,"reset_skins":false}` {
		t.Fatalf("clearing writes %s", written)
	}
}

func TestEnumsCrossCommitSpacing(t *testing.T) {
	if written := enumsTestMarshal(t, CrossCommitSpacing{}); written != `{"enabled":false,"excluded_apps":[]}` {
		t.Fatalf("default writes %s", written)
	}
	got := enumsTestUnmarshal(t, `{"enabled":true}`, CrossCommitSpacing{ExcludedApps: []string{"x"}})
	if !got.Enabled || len(got.ExcludedApps) != 0 {
		t.Fatalf("%+v", got)
	}
	got = enumsTestUnmarshal(t, `{"excluded_apps":["code.exe","com.apple.Terminal"]}`, CrossCommitSpacing{Enabled: true})
	if got.Enabled || !reflect.DeepEqual(got.ExcludedApps, []string{"code.exe", "com.apple.Terminal"}) {
		t.Fatalf("%+v", got)
	}
	if written := enumsTestMarshal(t, got); written != `{"enabled":false,"excluded_apps":["code.exe","com.apple.Terminal"]}` {
		t.Fatalf("writes %s", written)
	}
	for _, document := range []string{`{"enabled":true,"unknown":1}`, `{"excluded_apps":null}`, `{"enabled":"yes"}`} {
		var value CrossCommitSpacing
		if err := sjson.Unmarshal([]byte(document), &value); err == nil {
			t.Fatalf("%s reads", document)
		}
	}
	spacing := CrossCommitSpacing{Enabled: true, ExcludedApps: []string{"Code.exe"}}
	for _, row := range []struct {
		application string
		enabled     bool
	}{
		{"notepad.exe", true},
		{"code.exe", false},
		{"CODE.EXE", false},
		{"", false},
		{" notepad.exe", false},
		{"a/b", false},
	} {
		if spacing.EnabledForApplication(row.application) != row.enabled {
			t.Errorf("%q", row.application)
		}
	}
	if (CrossCommitSpacing{ExcludedApps: []string{"x"}}).EnabledForApplication("y") {
		t.Fatal("disabled")
	}
	if !spacing.Validate() || (CrossCommitSpacing{ExcludedApps: []string{"a", "A"}}).Validate() {
		t.Fatal("Validate")
	}
}

func TestEnumsAppIdentifiers(t *testing.T) {
	for _, row := range []struct {
		id string
		ok bool
	}{
		{"com.apple.Safari", true},
		{"code.exe", true},
		{"firefox", true},
		{strings.Repeat("a", 64), true},
		{strings.Repeat("a", 65), false},
		{"", false},
		{" firefox", false},
		{"firefox　", false},
		{"fire fox", true},
		{"a\\b", false},
		{"a/b", false},
		{"a\u0000b", false},
		{"a\u009fb", false},
		{"İstanbul", true},
	} {
		if ValidAppListIdentifier(row.id) != row.ok {
			t.Errorf("%q: %v", row.id, !row.ok)
		}
	}
	rules := map[string]AppInputModeRule{"code.exe": AppInputModeEnglish, "com.apple.Safari": AppInputModeChinese}
	if !ValidAppInputModeRules(rules) {
		t.Fatal("valid rules")
	}
	rules["CODE.exe"] = AppInputModeChinese
	if ValidAppInputModeRules(rules) {
		t.Fatal("ASCII case duplicates")
	}
	// Only ASCII case folds: the dotted capital I is not i.
	if !ValidAppIdentifierList([]string{"İ", "i"}) {
		t.Fatal("non-ASCII case is distinct")
	}
	many := map[string]AppInputModeRule{}
	list := []string{}
	for i := range MaxAppInputModeRules + 1 {
		id := "app" + strings.Repeat("x", i)
		many[id] = AppInputModeChinese
		list = append(list, id)
	}
	if ValidAppInputModeRules(many) || ValidAppIdentifierList(list) {
		t.Fatal("33 entries")
	}
	if !ValidAppIdentifierList(list[:MaxAppInputModeRules]) || !ValidAppIdentifierList(nil) {
		t.Fatal("32 entries")
	}
	if written := enumsTestMarshal(t, map[string]AppInputModeRule{"b": AppInputModeEnglish, "a": AppInputModeChinese}); written != `{"a":"chinese","b":"english"}` {
		t.Fatalf("rules write %s", written)
	}
}

func TestEnumsLanguageSections(t *testing.T) {
	if written := enumsTestMarshal(t, KoreanPreferences{}); written != `{"layout":"dubeolsik"}` {
		t.Fatal(written)
	}
	if written := enumsTestMarshal(t, VietnamesePreferences{}); written != `{"input_method":"telex","tone_style":"modern"}` {
		t.Fatal(written)
	}
	if written := enumsTestMarshal(t, CantonesePreferences{}); written != `{"input_method":"jyutping"}` {
		t.Fatal(written)
	}
	if got := enumsTestUnmarshal(t, `{}`, KoreanPreferences{Layout: KoreanRomaja}); got != (KoreanPreferences{}) {
		t.Fatal("korean default")
	}
	if got := enumsTestUnmarshal(t, `{"tone_style":"classic"}`, VietnamesePreferences{InputMethod: VietnameseVni}); got != (VietnamesePreferences{ToneStyle: VietnameseToneClassic}) {
		t.Fatal("vietnamese default")
	}
	if got := enumsTestUnmarshal(t, `{"x":1}`, CantonesePreferences{InputMethod: CantoneseShuangpin}); !got.IsDefault() {
		t.Fatal("cantonese default")
	}
	if (CantonesePreferences{InputMethod: CantoneseShuangpin}).IsDefault() {
		t.Fatal("IsDefault")
	}
	for _, document := range []string{`{"layout":"qwerty"}`, `{"layout":null}`} {
		var value KoreanPreferences
		if err := sjson.Unmarshal([]byte(document), &value); err == nil {
			t.Fatalf("%s reads", document)
		}
	}
}

func TestEnumsSentenceAssociationPreferences(t *testing.T) {
	defaults := DefaultSentenceAssociationPreferences()
	want := `{"word_lattice":true,"neural_desktop":false,"neural_keyboard":true,"show_next_on_duplicate":false,"grammar_model":"none"}`
	if written := enumsTestMarshal(t, defaults); written != want {
		t.Fatalf("default writes %s", written)
	}
	tuned := defaults
	tuned.CollocationWeight = 2
	tuned.CollocationMaxLength = 0
	tuned.CollocationMinLength = 2
	tuned.CollocationPenalty = -14.5
	tuned.CollocationNonPenalty = 0
	tuned.CollocationWeakPenalty = -100
	tuned.CollocationRearPenalty = math.NaN()
	tuned.GrammarModel = GrammarModelBaguwenCompact
	wantTuned := `{"word_lattice":true,"neural_desktop":false,"neural_keyboard":true,"show_next_on_duplicate":false,"grammar_model":"baguwen_compact","sentence_collocation_weight":2.0,"sentence_collocation_max_length":0,"sentence_collocation_penalty":-14.5,"sentence_collocation_non_penalty":0.0,"sentence_collocation_rear_penalty":null}`
	if written := enumsTestMarshal(t, tuned); written != wantTuned {
		t.Fatalf("tuned writes %s", written)
	}
	if got := enumsTestUnmarshal(t, `{}`, tuned); !reflect.DeepEqual(got, defaults) {
		t.Fatalf("{} reads as %+v", got)
	}
	got := enumsTestUnmarshal(t, `{"word_lattice":false,"neural_desktop":true,"sentence_collocation_weight":3,"sentence_collocation_max_length":7,"sentence_collocation_min_length":-1,"sentence_collocation_penalty":-1e2,"unknown":[1]}`, defaults)
	expected := defaults
	expected.WordLattice = false
	expected.NeuralDesktop = true
	expected.CollocationWeight = 3
	expected.CollocationMaxLength = 7
	expected.CollocationMinLength = -1
	expected.CollocationPenalty = -100
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("reads as %+v", got)
	}
	// Wrong types, null, floats for an i32 and integers out of the i32 range read as the factory value.
	lenient := `{"sentence_collocation_weight":"2","sentence_collocation_max_length":6.0,"sentence_collocation_min_length":2147483648,"sentence_collocation_penalty":null,"sentence_collocation_non_penalty":[1],"sentence_collocation_weak_penalty":{"a":1},"sentence_collocation_rear_penalty":true}`
	if got := enumsTestUnmarshal(t, lenient, tuned); !reflect.DeepEqual(got, defaults) {
		t.Fatalf("lenient reads as %+v", got)
	}
	edges := enumsTestUnmarshal(t, `{"sentence_collocation_max_length":-2147483648,"sentence_collocation_min_length":-2147483649,"sentence_collocation_weight":18446744073709551615}`, defaults)
	if edges.CollocationMaxLength != math.MinInt32 || edges.CollocationMinLength != SentenceCollocationMinLengthDefault || edges.CollocationWeight != 18446744073709551615.0 {
		t.Fatalf("%+v", edges)
	}
	for _, document := range []string{`{"word_lattice":null}`, `{"grammar_model":"unknown"}`, `{"neural_keyboard":1}`, `null`, `[]`} {
		var value SentenceAssociationPreferences
		if err := sjson.Unmarshal([]byte(document), &value); err == nil {
			t.Fatalf("%s reads", document)
		}
	}
	type holder struct {
		Section SentenceAssociationPreferences `json:"sentence_association"`
	}
	pretty, err := sjson.MarshalPretty(holder{tuned})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pretty), "{\n  \"sentence_association\": {\n    \"word_lattice\": true,\n") || !strings.HasSuffix(string(pretty), "\"sentence_collocation_rear_penalty\": null\n  }\n}") {
		t.Fatalf("pretty form %s", pretty)
	}
}

// enumsTestEdition is a TouchSchemeOffers over a fixed set of entries.
type enumsTestEdition struct {
	offers  TouchKeyboardSchemeSet
	schemes int
}

func (e enumsTestEdition) OffersTouchScheme(scheme TouchKeyboardScheme) bool {
	return e.offers.Contains(scheme)
}

func (e enumsTestEdition) InputSchemeCount() int { return e.schemes }

func TestEnumsTouchKeyboardSchemeConstants(t *testing.T) {
	for i, scheme := range AllTouchKeyboardSchemes {
		if int(scheme) != i {
			t.Fatalf("ALL[%d] is %v", i, scheme)
		}
	}
	if written := enumsTestMarshal(t, DefaultTouchKeyboardSchemePreferences()); written != `{"enabled":["quanpin","nine_key","xiaohe","ziranma","microsoft","shoudao","wubi","handwriting"]}` {
		t.Fatalf("default writes %s", written)
	}
	if written := enumsTestMarshal(t, TouchKeyboardSchemePreferencesWithoutStoredList()); written != `{"enabled":["quanpin","nine_key","xiaohe","ziranma","microsoft","shoudao","wubi","japanese_nine_key","japanese","handwriting","korean"]}` {
		t.Fatalf("legacy writes %s", written)
	}
	selected := TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeCantoneseShuangpin, TouchSchemeQuanpin, TouchSchemeQuanpin), Selected: enumsTestPointer(TouchSchemeCantoneseShuangpin)}
	if written := enumsTestMarshal(t, selected); written != `{"enabled":["quanpin","cantonese_shuangpin"],"selected":"cantonese_shuangpin"}` {
		t.Fatalf("writes %s", written)
	}
	if written := enumsTestMarshal(t, TouchKeyboardSchemePreferences{}); written != `{"enabled":[]}` {
		t.Fatalf("empty writes %s", written)
	}
	if _, err := sjson.Marshal(TouchKeyboardSchemeSet(1 << 30)); err == nil {
		t.Fatal("a bit past the last scheme writes")
	}
	set := NewTouchKeyboardSchemeSet(TouchSchemeKorean, TouchSchemeWubi)
	if set.Len() != 2 || !set.Contains(TouchSchemeWubi) || set.Contains(TouchSchemeQuanpin) || set.Without(TouchSchemeWubi) != NewTouchKeyboardSchemeSet(TouchSchemeKorean) || set.String() != "{wubi, korean}" {
		t.Fatal("set operations")
	}
	if got := enumsTestUnmarshal(t, `["korean","wubi","korean"]`, TouchKeyboardSchemeSet(0)); got != set {
		t.Fatal("set reads")
	}
	var strict TouchKeyboardSchemeSet
	if err := sjson.Unmarshal([]byte(`["korean","newer"]`), &strict); err == nil {
		t.Fatal("the set itself is strict")
	}
}

func TestEnumsTouchKeyboardSchemePreferencesRead(t *testing.T) {
	legacy := TouchKeyboardSchemePreferencesWithoutStoredList()
	for _, row := range []struct {
		name     string
		document string
		want     TouchKeyboardSchemePreferences
	}{
		{"no list", `{}`, legacy},
		{"null list", `{"enabled":null,"selected":null}`, legacy},
		{"no list, selected", `{"selected":"korean"}`, TouchKeyboardSchemePreferences{Enabled: legacy.Enabled, Selected: enumsTestPointer(TouchSchemeKorean)}},
		{"stored empty list", `{"enabled":[]}`, TouchKeyboardSchemePreferences{}},
		{"retired only", `{"enabled":["thoughtful_reply"]}`, TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeQuanpin)}},
		{"newer only", `{"enabled":["a_newer_scheme","another"]}`, TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeQuanpin)}},
		{"mixed", `{"enabled":["korean","thoughtful_reply","a_newer_scheme","wubi","korean"]}`, TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeWubi, TouchSchemeKorean)}},
		{"enum form", `{"enabled":[{"stroke":null},{"thoughtful_reply":null}]}`, TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeStroke)}},
		{"retired selection", `{"enabled":["korean","wubi"],"selected":"thoughtful_reply"}`, TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeWubi, TouchSchemeKorean), Selected: enumsTestPointer(TouchSchemeWubi)}},
		{"retired selection, empty list", `{"enabled":[],"selected":"thoughtful_reply"}`, TouchKeyboardSchemePreferences{Selected: enumsTestPointer(TouchSchemeQuanpin)}},
		{"newer selection", `{"enabled":["korean"],"selected":"a_newer_scheme"}`, TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeKorean)}},
		{"selection not enabled", `{"enabled":["korean"],"selected":"tibetan","unknown":true}`, TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeKorean), Selected: enumsTestPointer(TouchSchemeTibetan)}},
	} {
		got := enumsTestUnmarshal(t, row.document, DefaultTouchKeyboardSchemePreferences())
		if !got.Equal(row.want) || !reflect.DeepEqual(got, row.want) {
			t.Errorf("%s: %v %v, want %v %v", row.name, got.Enabled, got.Selected, row.want.Enabled, row.want.Selected)
		}
	}
	for _, document := range []string{`{"enabled":[5]}`, `{"enabled":[null]}`, `{"enabled":"quanpin"}`, `{"selected":5}`, `{"enabled":[{"newer":null}]}`, `{"selected":{"quanpin":1}}`, `null`} {
		var value TouchKeyboardSchemePreferences
		if err := sjson.Unmarshal([]byte(document), &value); err == nil {
			t.Errorf("%s reads", document)
		}
	}
}

func TestEnumsStoredTouchKeyboardScheme(t *testing.T) {
	for _, row := range []struct {
		value any
		kind  StoredTouchKeyboardSchemeKind
		newer bool
	}{
		{"thoughtful_reply", StoredTouchSchemeRetiredThoughtfulReply, false},
		{"eighteen_key", StoredTouchSchemeCurrent, false},
		{"", StoredTouchSchemeNewer, true},
		{"Quanpin", StoredTouchSchemeNewer, true},
		{map[string]any{"quanpin": nil}, StoredTouchSchemeCurrent, false},
	} {
		kind, _, err := ClassifyStoredTouchKeyboardScheme(row.value)
		if err != nil || kind != row.kind || IsNewerStoredTouchKeyboardScheme(row.value) != row.newer {
			t.Errorf("%v: %v %v", row.value, kind, err)
		}
	}
	for _, value := range []any{nil, uint64(1), true, []any{"quanpin"}, map[string]any{"newer": nil}} {
		if _, _, err := ClassifyStoredTouchKeyboardScheme(value); err == nil || IsNewerStoredTouchKeyboardScheme(value) {
			t.Errorf("%v classifies", value)
		}
	}
}

func TestEnumsTouchKeyboardSchemePreferencesForEdition(t *testing.T) {
	everything := enumsTestEdition{offers: NewTouchKeyboardSchemeSet(AllTouchKeyboardSchemes[:]...), schemes: 10}
	if got := TouchKeyboardSchemePreferencesForEdition(everything); !got.Equal(DefaultTouchKeyboardSchemePreferences()) {
		t.Fatalf("full edition: %v", got.Enabled)
	}
	if got := TouchKeyboardSchemePreferencesLegacyForEdition(everything); !got.Equal(TouchKeyboardSchemePreferencesWithoutStoredList()) {
		t.Fatalf("full edition, legacy: %v", got.Enabled)
	}
	wubi := enumsTestEdition{offers: NewTouchKeyboardSchemeSet(TouchSchemeWubi, TouchSchemeHandwriting, TouchSchemeKorean), schemes: 2}
	if got := TouchKeyboardSchemePreferencesForEdition(wubi); !got.Equal(TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeWubi, TouchSchemeHandwriting)}) {
		t.Fatalf("wubi edition: %v %v", got.Enabled, got.Selected)
	}
	// A single-scheme edition enables every entry it offers, defaults or not.
	vietnamese := enumsTestEdition{offers: NewTouchKeyboardSchemeSet(TouchSchemeVietnamese), schemes: 1}
	if got := TouchKeyboardSchemePreferencesForEdition(vietnamese); !got.Equal(TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeVietnamese)}) {
		t.Fatalf("vietnamese edition: %v", got.Enabled)
	}
	// Handwriting first in ALL order selects the first other entry.
	handwritingFirst := enumsTestEdition{offers: NewTouchKeyboardSchemeSet(TouchSchemeHandwriting, TouchSchemeStroke), schemes: 1}
	got := TouchKeyboardSchemePreferencesForEdition(handwritingFirst)
	if !got.Equal(TouchKeyboardSchemePreferences{Enabled: NewTouchKeyboardSchemeSet(TouchSchemeHandwriting, TouchSchemeStroke), Selected: enumsTestPointer(TouchSchemeStroke)}) {
		t.Fatalf("handwriting first: %v %v", got.Enabled, got.Selected)
	}
	onlyHandwriting := enumsTestEdition{offers: NewTouchKeyboardSchemeSet(TouchSchemeHandwriting), schemes: 1}
	if got := TouchKeyboardSchemePreferencesForEdition(onlyHandwriting); got.Selected != nil {
		t.Fatal("no other entry to select")
	}
	if (TouchKeyboardSchemePreferences{}).FirstEnabled() != TouchSchemeQuanpin {
		t.Fatal("first enabled of nothing")
	}
}
