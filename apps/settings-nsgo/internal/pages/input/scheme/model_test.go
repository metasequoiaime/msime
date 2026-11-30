package scheme

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func TestTouchKeyboardInferenceFollowsTheDocument(t *testing.T) {
	cases := []struct {
		name string
		doc  touchDoc
		want string
	}{
		{"selected and shown", touchDoc{scheme: Quanpin, enabled: []string{"quanpin", "xiaohe"}, selected: "xiaohe"}, "xiaohe"},
		{"selected but hidden falls back to the scheme", touchDoc{scheme: Shuangpin, shuangpinProfile: "ziranma", enabled: []string{"quanpin", "ziranma"}, selected: "nine_key"}, "ziranma"},
		{"custom shuangpin uses xiaohe's face", touchDoc{scheme: Shuangpin, shuangpinProfile: "custom"}, "xiaohe"},
		{"nine-key quanpin", touchDoc{scheme: Quanpin, layout: "nine_key"}, "nine_key"},
		{"nine-key japanese", touchDoc{scheme: Japanese, layout: "nine_key"}, "japanese_nine_key"},
		{"nine-key shuangpin needs its keyboard shown", touchDoc{scheme: Quanpin, layout: "nine_key_shuangpin"}, "quanpin"},
		{"zhuyin nine-key", touchDoc{scheme: Zhuyin, layout: "nine_key", enabled: []string{"zhuyin_nine_key", "quanpin"}}, "zhuyin_nine_key"},
		{"a language keyboard that is off shows the remembered Chinese one", touchDoc{scheme: Cantonese, lastChinese: Wubi, enabled: []string{"wubi"}}, "wubi"},
		{"handwriting for the default scheme", touchDoc{scheme: Quanpin, layout: "handwriting"}, "handwriting"},
		{"nothing shown that fits", touchDoc{scheme: Korean, enabled: []string{"stroke"}}, "stroke"},
	}
	for _, c := range cases {
		if got := inferredTouchScheme(c.doc, Quanpin); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSelectingTouchKeyboardsWritesTheirScheme(t *testing.T) {
	d := touchDoc{scheme: Japanese, lastChinese: Wubi, enabled: []string{"quanpin", "japanese", "korean", "nine_key_shuangpin", "microsoft"}}
	check := func(touch string, want map[string]any) {
		t.Helper()
		got := chooseTouchScheme(d, touch, Quanpin)
		for k, v := range want {
			if !reflect.DeepEqual(got[k], v) {
				t.Errorf("%s: %s = %#v, want %#v", touch, k, got[k], v)
			}
		}
		sel, _ := got["touch_keyboard_schemes"].(map[string]any)
		if sel["selected"] != touch {
			t.Errorf("%s: selected %v", touch, sel["selected"])
		}
	}
	check("korean", map[string]any{"scheme": Korean, "last_chinese_scheme": Wubi, "touch_keyboard_layout": "twenty_six_key"})
	check("nine_key_shuangpin", map[string]any{"scheme": Quanpin, "last_chinese_scheme": Quanpin, "touch_keyboard_layout": "nine_key_shuangpin"})
	check("microsoft", map[string]any{"scheme": Shuangpin, "shuangpin_profile": "microsoft", "touch_keyboard_layout": "twenty_six_key"})
	check("cantonese_shuangpin", map[string]any{"scheme": Cantonese, "last_chinese_scheme": Cantonese})
	check("zhuyin_nine_key", map[string]any{"scheme": Zhuyin, "touch_keyboard_layout": "nine_key"})
	check("fourteen_key", map[string]any{"scheme": Quanpin, "touch_keyboard_layout": "fourteen_key"})
	// The wubi edition writes wubi for handwriting, so host-api does not fall back from a scheme it lacks.
	hw := chooseTouchScheme(touchDoc{scheme: Wubi}, "handwriting", Wubi)
	if hw["scheme"] != Wubi || hw["touch_keyboard_layout"] != "handwriting" || hw["last_chinese_scheme"] != Wubi {
		t.Errorf("handwriting on the wubi edition: %v", hw)
	}
}

func TestTogglingKeepsOneShownInPickerOrder(t *testing.T) {
	d := touchDoc{scheme: Quanpin, enabled: []string{"xiaohe", "quanpin"}, selected: "quanpin"}
	on := toggleTouchScheme(d, "nine_key", true, Quanpin)
	sel := on["touch_keyboard_schemes"].(map[string]any)
	if !reflect.DeepEqual(sel["enabled"], []any{"quanpin", "nine_key", "xiaohe"}) || sel["selected"] != "quanpin" {
		t.Errorf("turning on nine_key: %v", sel)
	}
	off := toggleTouchScheme(d, "quanpin", false, Quanpin)
	sel = off["touch_keyboard_schemes"].(map[string]any)
	if !reflect.DeepEqual(sel["enabled"], []any{"xiaohe"}) || sel["selected"] != "xiaohe" || off["scheme"] != Shuangpin {
		t.Errorf("hiding the current keyboard moves to the first shown: %v", off)
	}
	if toggleTouchScheme(touchDoc{enabled: []string{"quanpin"}}, "quanpin", false, Quanpin) != nil {
		t.Error("the last keyboard can be hidden")
	}
	legacy := toggleTouchScheme(touchDoc{scheme: Quanpin}, "stroke", true, Quanpin)
	list := legacy["touch_keyboard_schemes"].(map[string]any)["enabled"].([]any)
	if !slices.Contains(list, any("stroke")) || slices.Contains(list, any("cantonese")) || !slices.Contains(list, any("handwriting")) {
		t.Errorf("a document without a list starts from the legacy default: %v", list)
	}
}

func TestOfferedTouchKeyboardsFollowTheHostAndEdition(t *testing.T) {
	h := host{schemes: baseSchemes}
	got := offeredTouchSchemes(h)
	for _, s := range []string{"cantonese", "zhuyin", "stroke", "cantonese_shuangpin"} {
		if slices.Contains(got, s) {
			t.Errorf("%s offered without its scheme", s)
		}
	}
	h.edition = &edition{InputSchemes: []string{Japanese}, DefaultScheme: Japanese}
	got = offeredTouchSchemes(h)
	if !reflect.DeepEqual(got, []string{"japanese_nine_key", "japanese"}) {
		t.Errorf("the Japanese edition offers %v", got)
	}
}

func TestTablesNormalizeCompareAndExport(t *testing.T) {
	a := table{partInitials: {"zh": "V", "ch": ""}, partFinals: {"a": "a"}}
	if !sameTable(a, table{partInitials: {"zh": "v"}, partFinals: {"a": "a"}, partZero: {}}) {
		t.Error("case and empty keys change the table")
	}
	if !emptyTable(table{partFinals: {"a": ""}}) || emptyTable(a) {
		t.Error("emptyTable")
	}
	out := exportTable(a)
	var back map[string]map[string]string
	if err := json.Unmarshal(out, &back); err != nil || back[partInitials]["zh"] != "v" || len(back[partZero]) != 0 || out[len(out)-1] != '\n' {
		t.Errorf("export %s", out)
	}
	parsed, err := parseTable(out)
	if err != nil || !sameTable(parsed, a) {
		t.Errorf("an export does not import back: %v %v", parsed, err)
	}
}

func TestImportRefusesWhatIsNotATable(t *testing.T) {
	for in, kind := range map[string]string{
		`nope`:                       "notJSON",
		`[1]`:                        "notObject",
		`{"initials":{},"extra":{}}`: "unknownPart",
		`{"finals":[]}`:              "partNotObject",
		`{"zero_initials":{"a":1}}`:  "keyNotString",
	} {
		_, err := parseTable([]byte(in))
		pe, ok := err.(*parseError)
		if !ok || pe.kind != kind {
			t.Errorf("%s: %v, want %s", in, err, kind)
		}
	}
}

func TestMirrorsMustBePlainHTTPS(t *testing.T) {
	for mirror, ok := range map[string]bool{
		"":                        true,
		"https://mirror.example/": true,
		"http://mirror.example/":  false,
		"https:///path":           false,
		"https://a b/":            false,
		"https://user@host/":      false,
		"https://host/?q=1":       false,
		"https://host/　":          false,
	} {
		if validModelMirror(mirror) != ok {
			t.Errorf("validModelMirror(%q) = %v", mirror, !ok)
		}
	}
}

func TestSizesReadAsTheVoiceModelPageWritesThem(t *testing.T) {
	for n, want := range map[float64]string{0: "", 400: "1 KB", 12_345: "12 KB", 64_000_000: "64 MB", 1_250_000_000: "1.3 GB"} {
		if got := formatBytes(n); got != want {
			t.Errorf("formatBytes(%v) = %q, want %q", n, got, want)
		}
	}
}

func TestMenuEntriesFollowTheEdition(t *testing.T) {
	full := entriesFor(nil)
	if len(full) != len(menuEntries) {
		t.Fatalf("full lists %d entries", len(full))
	}
	wubi := entriesFor(&edition{InputSchemes: []string{Wubi, Japanese}, DefaultScheme: Wubi})
	var modes []string
	for _, e := range wubi {
		modes = append(modes, e.mode)
	}
	if !reflect.DeepEqual(modes, []string{"Hans", "Japanese", "Roman"}) || wubi[0].nameOf != "modeWubi" {
		t.Errorf("the wubi edition lists %v, Hans named %s", modes, wubi[0].nameOf)
	}
	japanese := entriesFor(&edition{InputSchemes: []string{Japanese}, DefaultScheme: Japanese})
	if japanese[0].language != "languageJapanese" || japanese[len(japanese)-1].language != "languageJapanese" {
		t.Errorf("the Japanese edition registers Hans and Roman under %s and %s", japanese[0].language, japanese[len(japanese)-1].language)
	}
	missing := missingEntries([]string{"x.Hans", "x.Roman", "x.Shuangpin"}, []string{Quanpin, Shuangpin, Wubi, Cantonese}, nil)
	var names []string
	for _, e := range missing {
		names = append(names, e.mode)
	}
	if !reflect.DeepEqual(names, []string{"Wubi", "Cantonese"}) {
		t.Errorf("missing %v", names)
	}
	groups := groupEntries(missing)
	if len(groups) != 2 || groups[0].language != "languageSimplified" || groups[1].language != "languageCantonese" {
		t.Errorf("groups %v", groups)
	}
}

func TestWubiSelectionKeysAreTwoDifferentPunctuationMarks(t *testing.T) {
	for _, c := range []struct {
		a, b string
		ok   bool
	}{{";", "'", true}, {";", ";", false}, {"a", "'", false}, {"", "'", false}, {"，", "'", false}, {"[", "`", true}} {
		if validWubiKeys(c.a, c.b) != c.ok {
			t.Errorf("validWubiKeys(%q, %q) = %v", c.a, c.b, !c.ok)
		}
	}
}
