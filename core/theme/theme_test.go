package theme

import (
	"math"
	"slices"
	"strings"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
)

// themeIDRow is one GlobalTheme variant with every value theme.rs gives it (crates/client-core/src/theme.rs:26-93).
type themeIDRow struct {
	theme     GlobalTheme
	id        string
	title     string
	base      bool
	platforms []hostplatform.Platform
	builtin   bool
}

var themeIDRows = []themeIDRow{
	{System, "system", "跟随系统", true, nil, false},
	{Native, "native", "原生", false, []hostplatform.Platform{hostplatform.IOS}, false},
	{Shuishan, "shuishan", "水杉", true, nil, true},
	{Light, "light", "浅色", true, nil, true},
	{Paper, "paper", "纸白", true, nil, true},
	{Night, "night", "夜青", true, nil, true},
	{Ink, "ink", "墨", true, nil, true},
	{Custom, "custom", "自定义", false, nil, false},
}

var themeAllPlatforms = []hostplatform.Platform{hostplatform.Windows, hostplatform.MacOS, hostplatform.Linux, hostplatform.Android, hostplatform.IOS, hostplatform.Harmony}

func TestThemeGlobalThemeTable(t *testing.T) {
	if len(All) != len(themeIDRows) {
		t.Fatalf("All has %d themes, the table %d", len(All), len(themeIDRows))
	}
	var zero GlobalTheme
	if zero != System {
		t.Fatalf("the zero value is %v, want system (the Rust default)", zero)
	}
	for i, row := range themeIDRows {
		if All[i] != row.theme {
			t.Errorf("All[%d] = %v, want %v", i, All[i], row.theme)
		}
		if got := row.theme.ID(); got != row.id {
			t.Errorf("%v.ID() = %q, want %q", row.theme, got, row.id)
		}
		if got := row.theme.String(); got != row.id {
			t.Errorf("%v.String() = %q, want %q", row.theme, got, row.id)
		}
		if got, ok := FromID(row.id); !ok || got != row.theme {
			t.Errorf("FromID(%q) = %v, %v", row.id, got, ok)
		}
		if got := row.theme.Title(); got != row.title {
			t.Errorf("%v.Title() = %q, want %q", row.theme, got, row.title)
		}
		if got := row.theme.IsBase(); got != row.base {
			t.Errorf("%v.IsBase() = %v, want %v", row.theme, got, row.base)
		}
		platforms := row.theme.Platforms()
		if (platforms == nil) != (row.platforms == nil) || !slices.Equal(platforms, row.platforms) {
			t.Errorf("%v.Platforms() = %v, want %v", row.theme, platforms, row.platforms)
		}
		for _, platform := range themeAllPlatforms {
			want := row.platforms == nil || slices.Contains(row.platforms, platform)
			if got := row.theme.IsOfferedOn(platform); got != want {
				t.Errorf("%v.IsOfferedOn(%v) = %v, want %v", row.theme, platform, got, want)
			}
		}
		builtin, ok := row.theme.Builtin()
		if ok != row.builtin || (ok && builtin.ID != row.theme) {
			t.Errorf("%v.Builtin() = %v, %v", row.theme, builtin.ID, ok)
		}
	}
	// Platforms hands out a new slice, so a caller cannot change the table.
	Native.Platforms()[0] = hostplatform.Android
	if !slices.Equal(Native.Platforms(), []hostplatform.Platform{hostplatform.IOS}) {
		t.Error("changing the slice Platforms returned changed the table")
	}
	invalid := GlobalTheme(len(All))
	if invalid.ID() != "" || invalid.Title() != "" {
		t.Errorf("a value outside All has id %q and title %q", invalid.ID(), invalid.Title())
	}
	if _, err := invalid.MarshalText(); err == nil {
		t.Error("a value outside All was written")
	}
}

func TestThemeFromIDIsStrict(t *testing.T) {
	for _, id := range []string{"", "System", "SYSTEM", " system", "system ", "shuishan\x00", "dark", "default", "seasons", "siji", "nativ", "customs"} {
		if got, ok := FromID(id); ok {
			t.Errorf("FromID(%q) = %v, want none", id, got)
		}
	}
}

func TestThemeSerdeNames(t *testing.T) {
	for _, row := range themeIDRows {
		data, err := sjson.Marshal(row.theme)
		if err != nil {
			t.Fatal(err)
		}
		if want := `"` + row.id + `"`; string(data) != want {
			t.Errorf("Marshal(%v) = %s, want %s", row.theme, data, want)
		}
		var back GlobalTheme = Custom
		if row.theme == Custom {
			back = System
		}
		if err := sjson.Unmarshal(data, &back); err != nil || back != row.theme {
			t.Errorf("Unmarshal(%s) = %v, %v", data, back, err)
		}
	}
	for _, input := range []string{`"System"`, `"unknown"`, `""`} {
		var theme GlobalTheme
		err := sjson.Unmarshal([]byte(input), &theme)
		if err == nil {
			t.Errorf("Unmarshal(%s) succeeded", input)
			continue
		}
		want := "unknown variant `" + strings.Trim(input, `"`) + "`, expected one of `system`, `native`, `shuishan`, `light`, `paper`, `night`, `ink`, `custom`"
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Unmarshal(%s) error %q does not carry %q", input, err, want)
		}
	}
	for _, input := range []string{`0`, `null`, `true`, `{}`} {
		var theme GlobalTheme
		if err := sjson.Unmarshal([]byte(input), &theme); err == nil {
			t.Errorf("Unmarshal(%s) succeeded", input)
		}
	}

	for _, row := range []struct {
		appearance Appearance
		id         string
	}{{AppearanceLight, "light"}, {AppearanceDark, "dark"}} {
		data, err := sjson.Marshal(row.appearance)
		if err != nil || string(data) != `"`+row.id+`"` {
			t.Errorf("Marshal(%v) = %s, %v", row.appearance, data, err)
		}
		var back Appearance
		if err := sjson.Unmarshal(data, &back); err != nil || back != row.appearance {
			t.Errorf("Unmarshal(%s) = %v, %v", data, back, err)
		}
	}
	var appearance Appearance
	if err := sjson.Unmarshal([]byte(`"Dark"`), &appearance); err == nil || !strings.Contains(err.Error(), "unknown variant `Dark`, expected one of `light`, `dark`") {
		t.Errorf("Unmarshal(\"Dark\") error = %v", err)
	}
	for _, input := range []string{`null`, `0`, `["dark"]`} {
		var appearance Appearance
		if err := sjson.Unmarshal([]byte(input), &appearance); err == nil {
			t.Errorf("Unmarshal(%s) into an appearance succeeded", input)
		}
	}
	// Inside a struct, as the preferences read global_theme: null is refused there too.
	var holder struct {
		Theme GlobalTheme `json:"global_theme"`
	}
	if err := sjson.Unmarshal([]byte(`{"global_theme":null}`), &holder); err == nil {
		t.Error("global_theme null was read")
	}
	if err := sjson.Unmarshal([]byte(`{"global_theme":"ink"}`), &holder); err != nil || holder.Theme != Ink {
		t.Errorf("global_theme \"ink\" read as %v, %v", holder.Theme, err)
	}
	if _, err := Appearance(0).MarshalText(); err == nil {
		t.Error("the zero appearance was written")
	}
}

// themeBuiltinRows is BUILTIN_THEMES, copied literal by literal from crates/client-core/src/theme.rs:128-194.
var themeBuiltinRows = [5]BuiltinTheme{
	{Shuishan, AppearanceDark, "#1E1F1C", "#2A2B27", "#7FE08E", "#FFFFFF", "#1E1F1C", "#2F302C", "#23241F", "#FFFFFF", "#9FB5A3"},
	{Light, AppearanceLight, "#E9E9E9", "#FFFFFF", "#005FB8", "#1A1A1A", "#E4E6EA", "#FFFFFF", "#C8CCD3", "#1A1A1A", "#6A6F76"},
	{Paper, AppearanceLight, "#E8E4DA", "#F7F5F0", "#2C7A4B", "#1A1E1B", "#E6E1D5", "#FBF9F4", "#D3CCBC", "#1A1E1B", "#6E6A5E"},
	{Night, AppearanceDark, "#0F1B22", "#16262F", "#4FD1C5", "#E6F1F4", "#0F1B22", "#1D3340", "#15252E", "#E6F1F4", "#86A6B0"},
	{Ink, AppearanceDark, "#0B0B0B", "#1A1A1A", "#FFFFFF", "#9A9A9A", "#111111", "#2A2A2A", "#1C1C1C", "#F2F2F2", "#9A9A9A"},
}

func TestThemeBuiltinTable(t *testing.T) {
	got := BuiltinThemes()
	if got != themeBuiltinRows {
		t.Fatalf("BuiltinThemes() = %+v\nwant %+v", got, themeBuiltinRows)
	}
	got[0].Accent = "#000000"
	if BuiltinThemes() != themeBuiltinRows {
		t.Fatal("changing the copy BuiltinThemes returned changed the table")
	}
	for _, row := range themeBuiltinRows {
		builtin, ok := row.ID.Builtin()
		if !ok || builtin != row {
			t.Errorf("%v.Builtin() = %+v, %v", row.ID, builtin, ok)
		}
	}
}

func TestThemeConstants(t *testing.T) {
	for _, c := range []struct{ name, got, want string }{
		{"BuiltinCandidateBorder", BuiltinCandidateBorder, "#0000001F"},
		{"SelectedAlpha", SelectedAlpha, "24"},
		{"HoverAlpha", HoverAlpha, "0F"},
		{"CustomKeyboardSecondaryAlpha", CustomKeyboardSecondaryAlpha, "99"},
		{"PickedNumberAlpha", PickedNumberAlpha, "9D"},
	} {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
}

// themePaletteRows is the JSON serde_json writes for preview(), candidate() and keyboard() of each built-in theme (theme.rs:273-314), in the Serialize member order; on_accent is black or white by the accent's WCAG luminance against 0.179.
var themePaletteRows = []struct {
	theme                        GlobalTheme
	preview, candidate, keyboard string
}{
	{
		Shuishan,
		`{"background":"#1E1F1C","panel":"#2A2B27","accent":"#7FE08E","text":"#FFFFFF"}`,
		`{"surface":"#2A2B27","border":"#0000001F","text":"#FFFFFF","number":"#9FB5A3","secondary":"#9FB5A3","accent":"#7FE08E","selected":"#7FE08E24","selected_text":"#7FE08E","selected_number":"#9FB5A3","hover":"#FFFFFF0F","show_selected_bar":null}`,
		`{"background":"#1E1F1C","key":"#2F302C","function_key":"#23241F","text":"#FFFFFF","secondary":"#9FB5A3","accent":"#7FE08E","on_accent":"#000000"}`,
	},
	{
		Light,
		`{"background":"#E9E9E9","panel":"#FFFFFF","accent":"#005FB8","text":"#1A1A1A"}`,
		`{"surface":"#FFFFFF","border":"#0000001F","text":"#1A1A1A","number":"#6A6F76","secondary":"#6A6F76","accent":"#005FB8","selected":"#005FB824","selected_text":"#005FB8","selected_number":"#6A6F76","hover":"#1A1A1A0F","show_selected_bar":null}`,
		`{"background":"#E4E6EA","key":"#FFFFFF","function_key":"#C8CCD3","text":"#1A1A1A","secondary":"#6A6F76","accent":"#005FB8","on_accent":"#FFFFFF"}`,
	},
	{
		Paper,
		`{"background":"#E8E4DA","panel":"#F7F5F0","accent":"#2C7A4B","text":"#1A1E1B"}`,
		`{"surface":"#F7F5F0","border":"#0000001F","text":"#1A1E1B","number":"#6E6A5E","secondary":"#6E6A5E","accent":"#2C7A4B","selected":"#2C7A4B24","selected_text":"#2C7A4B","selected_number":"#6E6A5E","hover":"#1A1E1B0F","show_selected_bar":null}`,
		`{"background":"#E6E1D5","key":"#FBF9F4","function_key":"#D3CCBC","text":"#1A1E1B","secondary":"#6E6A5E","accent":"#2C7A4B","on_accent":"#FFFFFF"}`,
	},
	{
		Night,
		`{"background":"#0F1B22","panel":"#16262F","accent":"#4FD1C5","text":"#E6F1F4"}`,
		`{"surface":"#16262F","border":"#0000001F","text":"#E6F1F4","number":"#86A6B0","secondary":"#86A6B0","accent":"#4FD1C5","selected":"#4FD1C524","selected_text":"#4FD1C5","selected_number":"#86A6B0","hover":"#E6F1F40F","show_selected_bar":null}`,
		`{"background":"#0F1B22","key":"#1D3340","function_key":"#15252E","text":"#E6F1F4","secondary":"#86A6B0","accent":"#4FD1C5","on_accent":"#000000"}`,
	},
	{
		Ink,
		`{"background":"#0B0B0B","panel":"#1A1A1A","accent":"#FFFFFF","text":"#9A9A9A"}`,
		`{"surface":"#1A1A1A","border":"#0000001F","text":"#9A9A9A","number":"#9A9A9A","secondary":"#9A9A9A","accent":"#FFFFFF","selected":"#FFFFFF24","selected_text":"#FFFFFF","selected_number":"#9A9A9A","hover":"#9A9A9A0F","show_selected_bar":null}`,
		`{"background":"#111111","key":"#2A2A2A","function_key":"#1C1C1C","text":"#F2F2F2","secondary":"#9A9A9A","accent":"#FFFFFF","on_accent":"#000000"}`,
	},
}

func themeMarshal(t *testing.T, v any) string {
	t.Helper()
	data, err := sjson.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestThemeBuiltinPalettes(t *testing.T) {
	if len(themePaletteRows) != len(themeBuiltinRows) {
		t.Fatalf("%d palette rows for %d built-in themes", len(themePaletteRows), len(themeBuiltinRows))
	}
	for _, row := range themePaletteRows {
		builtin, ok := row.theme.Builtin()
		if !ok {
			t.Fatalf("%v has no built-in palette", row.theme)
		}
		if got := themeMarshal(t, builtin.Preview()); got != row.preview {
			t.Errorf("%v preview = %s\nwant %s", row.theme, got, row.preview)
		}
		if got := themeMarshal(t, builtin.Candidate()); got != row.candidate {
			t.Errorf("%v candidate = %s\nwant %s", row.theme, got, row.candidate)
		}
		if got := themeMarshal(t, builtin.Keyboard()); got != row.keyboard {
			t.Errorf("%v keyboard = %s\nwant %s", row.theme, got, row.keyboard)
		}
		// The palettes read back to the same values.
		var candidate CandidateThemePalette
		if err := sjson.Unmarshal([]byte(row.candidate), &candidate); err != nil {
			t.Fatal(err)
		}
		if got := themeMarshal(t, candidate); got != row.candidate {
			t.Errorf("%v candidate read back as %s", row.theme, got)
		}
		var keyboard KeyboardThemePalette
		if err := sjson.Unmarshal([]byte(row.keyboard), &keyboard); err != nil {
			t.Fatal(err)
		}
		if keyboard != builtin.Keyboard() {
			t.Errorf("%v keyboard read back as %+v", row.theme, keyboard)
		}
	}
}

func TestThemePalettesDenyUnknownFields(t *testing.T) {
	var candidate CandidateThemePalette
	if err := sjson.Unmarshal([]byte(`{"surface":"#FFFFFF","shadow":"#000000"}`), &candidate); err == nil {
		t.Error("a candidate palette with an unknown member was read")
	}
	// Every member of the candidate palette is an Option, so serde reads a partial or empty object as the Default with those slots set.
	candidate = CandidateThemePalette{}
	if err := sjson.Unmarshal([]byte(`{"surface":"#FFFFFF","show_selected_bar":true}`), &candidate); err != nil {
		t.Fatal(err)
	}
	if candidate.Surface == nil || *candidate.Surface != "#FFFFFF" || candidate.ShowSelectedBar == nil || !*candidate.ShowSelectedBar || candidate.Border != nil {
		t.Errorf("partial candidate palette read as %+v", candidate)
	}
	if got := themeMarshal(t, CandidateThemePalette{}); got != `{"surface":null,"border":null,"text":null,"number":null,"secondary":null,"accent":null,"selected":null,"selected_text":null,"selected_number":null,"hover":null,"show_selected_bar":null}` {
		t.Errorf("the default candidate palette is written as %s", got)
	}
	var keyboard KeyboardThemePalette
	if err := sjson.Unmarshal([]byte(`{"background":"#000000","key":"#000000","function_key":"#000000","text":"#000000","secondary":"#000000","accent":"#000000","on_accent":"#000000","extra":"#000000"}`), &keyboard); err == nil {
		t.Error("a keyboard palette with an unknown member was read")
	}
}

func TestThemeKeyboardPanicsOnAMalformedAccent(t *testing.T) {
	for _, accent := range []string{"", "#12345", "123456", "#GGGGGG"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Keyboard() with accent %q did not panic", accent)
				}
			}()
			BuiltinTheme{Accent: accent}.Keyboard()
		}()
	}
}

func TestThemeRGB(t *testing.T) {
	for _, row := range []struct {
		color uint32
		want  string
	}{
		{0, "#000000"},
		{0xFFFFFF, "#FFFFFF"},
		{0xabcdef, "#ABCDEF"},
		{0x7FE08E, "#7FE08E"},
		{0x12, "#000012"},
		{0xFF123456, "#123456"},
		{0xFFFFFFFF, "#FFFFFF"},
	} {
		if got := RGB(row.color); got != row.want {
			t.Errorf("RGB(%#x) = %q, want %q", row.color, got, row.want)
		}
	}
}

func TestThemeLuminanceAndReadableText(t *testing.T) {
	for _, row := range []struct {
		color     uint32
		luminance float64
		readable  uint32
	}{
		{0x000000, 0, 0xFFFFFF},
		{0xFFFFFF, 1, 0},
		{0x808080, 0.21586050011389923, 0},
		{0x7FE08E, 0.5977632902006565, 0},
		{0x005FB8, 0.11645109658093131, 0xFFFFFF},
		{0x2C7A4B, 0.14962539759788632, 0xFFFFFF},
		{0x4FD1C5, 0.5129441062879089, 0},
		// 0x0A/255 sits below the 0.04045 knee, so it takes the linear branch.
		{0x0A0A0A, 10.0 / 255.0 / 12.92, 0xFFFFFF},
		// Only the low 24 bits are colour.
		{0xFF000000, 0, 0xFFFFFF},
	} {
		got := Luminance(row.color)
		if math.Abs(got-row.luminance) > 1e-12 {
			t.Errorf("Luminance(%#x) = %v, want %v", row.color, got, row.luminance)
		}
		if got := ReadableText(row.color); got != row.readable {
			t.Errorf("ReadableText(%#x) = %#x, want %#x", row.color, got, row.readable)
		}
	}
}

func TestThemeIsSelectableID(t *testing.T) {
	for _, row := range []struct {
		id   string
		want bool
	}{
		// Global theme ids are refused, except native, which was a valid folder name before it became a theme.
		{"system", false},
		{"shuishan", false},
		{"light", false},
		{"paper", false},
		{"night", false},
		{"ink", false},
		{"custom", false},
		{"native", true},
		// Names msime-windows' built-in looks or default once took remain valid settings values.
		{"default", true},
		{"dark", true},
		{"my.skin", true},
		{"skin-2", true},
		{"9lives", true},
		// Not the shape of a folder name.
		{"", false},
		{"Light", false},
		{".hidden", false},
		{"-dash", false},
		{"a/b", false},
		{"a b", false},
		{strings.Repeat("a", 64), true},
		{strings.Repeat("a", 65), false},
	} {
		if got := IsSelectableID(row.id); got != row.want {
			t.Errorf("IsSelectableID(%q) = %v, want %v", row.id, got, row.want)
		}
	}
}
