package prefs

import (
	"reflect"
	"runtime"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

// enumsTestCase is one unit enum: its Go type (through a pointer to the zero value), its serde names in Rust declaration order as the Rust source spells them, the name of the Rust #[default] variant ("" when it has none, then the zero value is the first variant), and whether its Deserialize is the lenient hand-written one.
type enumsTestCase struct {
	rust     string
	zero     any
	declared []string
	def      string
	lenient  bool
}

var enumsTestCases = []enumsTestCase{
	{"UpdateChannel", new(UpdateChannel), []string{"stable", "beta", "nightly"}, "stable", true},
	{"CandidateTranslationScope", new(CandidateTranslationScope), []string{"highlighted", "all"}, "highlighted", true},
	{"TraditionalVariant", new(TraditionalVariant), []string{"s2t", "s2tw", "s2twp"}, "s2t", false},
	{"TouchKeyboardLayout", new(TouchKeyboardLayout), []string{"twenty_six_key", "nine_key", "handwriting", "fourteen_key", "nine_key_shuangpin", "eighteen_key"}, "twenty_six_key", false},
	{"TouchShuangpinLayout", new(TouchShuangpinLayout), []string{"twenty_six_key", "fourteen_key", "eighteen_key"}, "twenty_six_key", false},
	{"TouchWubiLayout", new(TouchWubiLayout), []string{"twenty_six_key", "fourteen_key"}, "twenty_six_key", false},
	{"TouchTwentySixKeyStyle", new(TouchTwentySixKeyStyle), []string{"standard", "comma_period", "long_space", "emoji"}, "standard", true},
	{"TouchFourteenKeyStyle", new(TouchFourteenKeyStyle), []string{"standard", "long_space", "emoji"}, "standard", true},
	{"TouchFourteenKeyLetterWidths", new(TouchFourteenKeyLetterWidths), []string{"equal", "varied"}, "equal", true},
	{"TouchNineKeyStyle", new(TouchNineKeyStyle), []string{"standard", "comma_period", "emoji", "tall_return"}, "standard", true},
	{"TouchNumberPadSpace", new(TouchNumberPadSpace), []string{"platform_default", "right_column", "after_zero", "before_zero"}, "platform_default", true},
	{"TouchLanguageKeySide", new(TouchLanguageKeySide), []string{"right", "left"}, "right", true},
	{"TouchNineKeySwipeDigits", new(TouchNineKeySwipeDigits), []string{"off", "up", "down"}, "off", true},
	{"NextWordPredictionButtons", new(NextWordPredictionButtons), []string{"expand_only", "close_and_expand", "close_only"}, "expand_only", true},
	{"NumberKeypadOrder", new(NumberKeypadOrder), []string{"phone", "calculator"}, "phone", false},
	{"TextEditButton", new(TextEditButton), []string{"copy", "paste", "select_all", "cut", "space", "number_pad", "delete", "select_line"}, "", false},
	{"TwentySixKeyNumberLayout", new(TwentySixKeyNumberLayout), []string{"row", "nine_key"}, "row", false},
	{"TouchSpellingPosition", new(TouchSpellingPosition), []string{"editor", "candidate_bar"}, "editor", false},
	{"TouchSkinKeyShape", new(TouchSkinKeyShape), []string{"rounded", "capsule", "ticket", "pebble"}, "", false},
	{"TouchSkinKeyMaterial", new(TouchSkinKeyMaterial), []string{"flat", "raised", "glass", "paper"}, "", false},
	{"InputScheme", new(InputScheme), []string{"quanpin", "shuangpin", "wubi", "japanese", "korean", "cantonese", "zhuyin", "vietnamese", "tibetan", "stroke"}, "quanpin", false},
	{"ChineseScheme", new(ChineseScheme), []string{"quanpin", "shuangpin", "wubi", "cantonese", "zhuyin", "stroke"}, "", false},
	{"KoreanLayout", new(KoreanLayout), []string{"dubeolsik", "romaja"}, "dubeolsik", false},
	{"CantoneseInputMethod", new(CantoneseInputMethod), []string{"jyutping", "shuangpin"}, "jyutping", false},
	{"VietnameseInputMethod", new(VietnameseInputMethod), []string{"telex", "vni"}, "telex", false},
	{"VietnameseToneStyle", new(VietnameseToneStyle), []string{"modern", "classic"}, "modern", false},
	{"TouchKeyboardScheme", new(TouchKeyboardScheme), []string{"quanpin", "nine_key", "xiaohe", "ziranma", "microsoft", "shoudao", "wubi", "japanese_nine_key", "japanese", "handwriting", "korean", "cantonese", "zhuyin", "vietnamese", "tibetan", "stroke", "zhuyin_nine_key", "fourteen_key", "nine_key_shuangpin", "eighteen_key", "cantonese_shuangpin"}, "", false},
	{"DefaultImeMode", new(DefaultImeMode), []string{"chinese", "english"}, "", false},
	{"ImeModeScope", new(ImeModeScope), []string{"app", "global"}, "app", false},
	{"AppInputModeRule", new(AppInputModeRule), []string{"chinese", "english"}, "", false},
	{"CharacterWidthPreference", new(CharacterWidthPreference), []string{"halfwidth", "fullwidth"}, "halfwidth", false},
	{"PunctuationLock", new(PunctuationLock), []string{"follow", "chinese", "english"}, "follow", false},
	{"QuoteStyle", new(QuoteStyle), []string{"curly", "corner", "corner_when_traditional"}, "curly", false},
	{"BracketStyle", new(BracketStyle), []string{"solid", "hollow"}, "solid", false},
	{"TranslationTargetLanguage", new(TranslationTargetLanguage), []string{"en", "fr", "ja", "es", "ru", "de", "ko"}, "en", false},
	{"GrammarModel", new(GrammarModel), []string{"none", "wanxiang", "baguwen_word", "baguwen_compact", "baishuang"}, "none", false},
	{"ThemeMode", new(ThemeMode), []string{"dark", "light", "system"}, "system", false},
	{"SettingsTheme", new(SettingsTheme), []string{"follow", "dark", "light"}, "follow", false},
	{"CandidateLayout", new(CandidateLayout), []string{"horizontal", "vertical"}, "vertical", false},
	{"CandidateCountMode", new(CandidateCountMode), []string{"fixed", "adaptive"}, "fixed", false},
	{"CandidateFontWeight", new(CandidateFontWeight), []string{"regular", "medium", "semibold", "bold"}, "regular", false},
	{"CandidatePreeditStyle", new(CandidatePreeditStyle), []string{"pinyin", "empty"}, "pinyin", false},
	{"PreeditStyle", new(PreeditStyle), []string{"raw", "pinyin", "empty"}, "raw", false},
}

func enumsTestDecode(c enumsTestCase, document string) (reflect.Value, error) {
	target := reflect.New(reflect.TypeOf(c.zero).Elem())
	err := sjson.Unmarshal([]byte(document), target.Interface())
	return target.Elem(), err
}

func enumsTestEncode(t *testing.T, value reflect.Value) string {
	t.Helper()
	compact, err := sjson.Marshal(value.Interface())
	if err != nil {
		t.Fatalf("Marshal(%v): %v", value, err)
	}
	pretty, err := sjson.MarshalPretty(value.Interface())
	if err != nil {
		t.Fatalf("MarshalPretty(%v): %v", value, err)
	}
	if string(compact) != string(pretty) {
		t.Fatalf("a string encodes differently in pretty mode: %s vs %s", compact, pretty)
	}
	return string(compact)
}

func TestEnumsWireStringsRoundTrip(t *testing.T) {
	for _, c := range enumsTestCases {
		t.Run(c.rust, func(t *testing.T) {
			typ := reflect.TypeOf(c.zero).Elem()
			for i := range 256 {
				value := reflect.New(typ).Elem()
				value.SetUint(uint64(i))
				_, err := sjson.Marshal(value.Interface())
				if i < len(c.declared) {
					if err != nil {
						t.Fatalf("value %d does not encode: %v", i, err)
					}
				} else if err == nil {
					t.Fatalf("value %d past the last variant encodes", i)
				}
			}
			seen := map[uint64]bool{}
			for _, name := range c.declared {
				value, err := enumsTestDecode(c, `"`+name+`"`)
				if err != nil {
					t.Fatalf("%q: %v", name, err)
				}
				if got := enumsTestEncode(t, value); got != `"`+name+`"` {
					t.Fatalf("%q encodes as %s", name, got)
				}
				if seen[value.Uint()] {
					t.Fatalf("%q reads as a value another name has", name)
				}
				seen[value.Uint()] = true
				if got := value.Interface().(interface{ String() string }).String(); got != name {
					t.Fatalf("String of %q is %q", name, got)
				}
			}
		})
	}
}

func TestEnumsZeroValueIsTheRustDefault(t *testing.T) {
	for _, c := range enumsTestCases {
		t.Run(c.rust, func(t *testing.T) {
			want := c.def
			if want == "" {
				want = c.declared[0]
			}
			if got := enumsTestEncode(t, reflect.ValueOf(c.zero).Elem()); got != `"`+want+`"` {
				t.Fatalf("zero value encodes as %s, want %q", got, want)
			}
		})
	}
}

func TestEnumsUnknownAndMistypedValues(t *testing.T) {
	for _, c := range enumsTestCases {
		t.Run(c.rust, func(t *testing.T) {
			for _, document := range []string{`5`, `true`, `null`, `["` + c.declared[0] + `"]`, `1.5`} {
				if _, err := enumsTestDecode(c, document); err == nil {
					t.Errorf("%s reads", document)
				}
			}
			mapForm := `{"` + c.declared[len(c.declared)-1] + `":null}`
			value, err := enumsTestDecode(c, `"a_newer_value"`)
			if c.lenient {
				if err != nil {
					t.Fatalf("an unknown string fails: %v", err)
				}
				if !value.IsZero() {
					t.Fatalf("an unknown string reads as %v, not the default", value)
				}
				// The hand-written Deserialize reads String::deserialize, which has no enum form.
				if _, err := enumsTestDecode(c, mapForm); err == nil {
					t.Fatalf("%s reads", mapForm)
				}
				return
			}
			if err == nil {
				t.Fatalf("an unknown string reads as %v", value)
			}
			want := "unknown variant `a_newer_value`, expected one of `" + strings.Join(c.declared, "`, `") + "`"
			if !strings.HasSuffix(err.Error(), want) {
				t.Fatalf("error %q, want %q", err, want)
			}
			// serde_json's externally tagged form of a unit variant.
			value, err = enumsTestDecode(c, mapForm)
			if err != nil {
				t.Fatalf("%s: %v", mapForm, err)
			}
			if got := enumsTestEncode(t, value); got != `"`+c.declared[len(c.declared)-1]+`"` {
				t.Fatalf("%s reads as %s", mapForm, got)
			}
			for _, document := range []string{`{"` + c.declared[0] + `":1}`, `{}`, `{"` + c.declared[0] + `":null,"x":null}`, `{"a_newer_value":null}`} {
				if _, err := enumsTestDecode(c, document); err == nil {
					t.Errorf("%s reads", document)
				}
			}
		})
	}
}

func TestEnumsParseIsStrict(t *testing.T) {
	if v, ok := ParseUpdateChannel("beta"); !ok || v != UpdateChannelBeta {
		t.Fatal("beta")
	}
	for _, bad := range []string{"", "Beta", "stable ", "unknown"} {
		if _, ok := ParseUpdateChannel(bad); ok {
			t.Fatalf("%q parses", bad)
		}
		if _, ok := ParseTouchNineKeyStyle(bad); ok {
			t.Fatalf("%q parses", bad)
		}
	}
	if v, ok := ParseTouchNineKeyStyle("tall_return"); !ok || v != TouchNineKeyTallReturn {
		t.Fatal("tall_return")
	}
	if v, ok := ParseCandidateTranslationScope("all"); !ok || v != CandidateTranslationAll {
		t.Fatal("all")
	}
}

func TestEnumsTraditionalVariantCodes(t *testing.T) {
	for code, want := range []TraditionalVariant{TraditionalStandard, TraditionalTaiwan, TraditionalTaiwanPhrases} {
		got, ok := TraditionalVariantFromCode(uint32(code))
		if !ok || got != want {
			t.Fatalf("code %d", code)
		}
	}
	if _, ok := TraditionalVariantFromCode(3); ok {
		t.Fatal("code 3")
	}
}

func TestEnumsChineseSchemeOf(t *testing.T) {
	chinese := map[InputScheme]ChineseScheme{
		InputSchemeQuanpin:   ChineseSchemeQuanpin,
		InputSchemeShuangpin: ChineseSchemeShuangpin,
		InputSchemeWubi:      ChineseSchemeWubi,
		InputSchemeCantonese: ChineseSchemeCantonese,
		InputSchemeZhuyin:    ChineseSchemeZhuyin,
		InputSchemeStroke:    ChineseSchemeStroke,
	}
	for scheme := InputSchemeQuanpin; scheme <= InputSchemeStroke; scheme++ {
		got, ok := ChineseSchemeOf(scheme)
		want, chineseScheme := chinese[scheme]
		if ok != chineseScheme || got != want {
			t.Fatalf("%v: %v %v", scheme, got, ok)
		}
		if ok && got.InputScheme() != scheme {
			t.Fatalf("%v does not map back", scheme)
		}
	}
}

func TestEnumsDefaultImeModeFollowsThePlatform(t *testing.T) {
	want := DefaultImeModeChinese
	if runtime.GOOS == "windows" {
		want = DefaultImeModeEnglish
	}
	if got := DefaultDefaultImeMode(); got != want {
		t.Fatalf("%v on %s", got, runtime.GOOS)
	}
}

func TestEnumsCandidateFontWeightValues(t *testing.T) {
	for _, row := range []struct {
		weight         CandidateFontWeight
		value, preedit uint16
	}{
		{CandidateFontRegular, 400, 600},
		{CandidateFontMedium, 500, 600},
		{CandidateFontSemibold, 600, 600},
		{CandidateFontBold, 700, 700},
	} {
		if row.weight.Value() != row.value || row.weight.PreeditValue() != row.preedit {
			t.Fatalf("%v: %d %d", row.weight, row.weight.Value(), row.weight.PreeditValue())
		}
	}
}

func TestEnumsAccountPreferenceValue(t *testing.T) {
	for _, row := range []struct {
		document string
		kind     string
		written  string
	}{
		{`true`, "boolean", `true`},
		{`false`, "boolean", `false`},
		{`0`, "integer", `0`},
		{`-12`, "integer", `-12`},
		{`9223372036854775807`, "integer", `9223372036854775807`},
		{`-9223372036854775808`, "integer", `-9223372036854775808`},
		// A u64 above i64::MAX matches only Number.
		{`9223372036854775808`, "number", `9.223372036854776e+18`},
		{`1.0`, "number", `1.0`},
		{`1.5`, "number", `1.5`},
		{`1e21`, "number", `1e+21`},
		{`"text"`, "string", `"text"`},
		{`""`, "string", `""`},
	} {
		var value AccountPreferenceValue
		if err := sjson.Unmarshal([]byte(row.document), &value); err != nil {
			t.Fatalf("%s: %v", row.document, err)
		}
		if value.Kind().String() != row.kind {
			t.Fatalf("%s is %s, want %s", row.document, value.Kind(), row.kind)
		}
		written, err := sjson.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if string(written) != row.written {
			t.Fatalf("%s writes %s, want %s", row.document, written, row.written)
		}
	}
	for _, document := range []string{`null`, `[]`, `{}`, `[true]`} {
		var value AccountPreferenceValue
		if err := sjson.Unmarshal([]byte(document), &value); err == nil {
			t.Fatalf("%s reads", document)
		}
	}
	if v, ok := AccountNumber(2).Number(); !ok || v != 2 {
		t.Fatal("Number")
	}
	if _, ok := AccountNumber(2).Integer(); ok {
		t.Fatal("Integer of a Number")
	}
	if written, _ := sjson.Marshal(AccountNumber(2)); string(written) != `2.0` {
		t.Fatalf("Number(2.0) writes %s", written)
	}
	if written, _ := sjson.Marshal(AccountInteger(2)); string(written) != `2` {
		t.Fatalf("Integer(2) writes %s", written)
	}
	if written, _ := sjson.Marshal(map[string]AccountPreferenceValue{"b": AccountString("x"), "a": AccountBoolean(true)}); string(written) != `{"a":true,"b":"x"}` {
		t.Fatalf("map writes %s", written)
	}
}
