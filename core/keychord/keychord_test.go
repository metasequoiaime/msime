package keychord

import (
	"errors"
	"strings"
	"testing"
)

// keychordMust parses text and fails the test when it does not parse, like the Rust tests' chord helper.
func keychordMust(t *testing.T, text string) Chord {
	t.Helper()
	parsed, err := Parse(text)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return parsed
}

// Ported from key_chord.rs tests::parses_the_three_factory_bindings.
func TestKeychordParsesTheThreeFactoryBindings(t *testing.T) {
	for _, c := range []struct {
		text string
		want Chord
	}{
		{"Ctrl+Shift+KeyE", Chord{Key: LetterKey('E'), Modifiers: Modifiers{Ctrl: true, Shift: true}}},
		{"Ctrl+Shift+Space", Chord{Key: Space, Modifiers: Modifiers{Ctrl: true, Shift: true}}},
		{"Ctrl+Period", Chord{Key: Period, Modifiers: Modifiers{Ctrl: true}}},
	} {
		if got := keychordMust(t, c.text); got != c.want {
			t.Errorf("Parse(%q) = %+v, want %+v", c.text, got, c.want)
		}
	}
}

// Ported from key_chord.rs tests::formats_back_to_the_canonical_spelling.
func TestKeychordFormatsBackToTheCanonicalSpelling(t *testing.T) {
	for _, text := range []string{
		"Ctrl+Shift+KeyE",
		"Ctrl+Shift+Space",
		"Ctrl+Period",
		"Ctrl+Shift+KeyF",
		"Ctrl+F9",
		"Alt+Shift+Digit3",
		"Meta+Quote",
		"Ctrl+Alt+Shift+Meta+Backquote",
		"F12",
	} {
		if got := keychordMust(t, text).String(); got != text {
			t.Errorf("Parse(%q).String() = %q", text, got)
		}
	}
}

// Ported from key_chord.rs tests::round_trips_through_parse_and_format.
func TestKeychordRoundTripsThroughParseAndFormat(t *testing.T) {
	for _, text := range []string{
		"shift+ctrl+keye",
		"CONTROL+PERIOD",
		"Ctrl+Shift+Space",
		"option+command+semicolon",
		"Win+Slash",
		"super+bracketleft",
	} {
		parsed := keychordMust(t, text)
		if again := keychordMust(t, parsed.String()); again != parsed {
			t.Errorf("%q: reparsed %+v, want %+v", text, again, parsed)
		}
	}
}

// Ported from key_chord.rs tests::rejects_inputs_that_are_not_chords.
func TestKeychordRejectsInputsThatAreNotChords(t *testing.T) {
	for _, text := range []string{
		"",
		"   ",
		"Ctrl+",
		"Ctrl+Shift",
		"Ctrl++Space",
		"+Space",
		"KeyE+Ctrl",
		"Ctrl+KeyEE",
		"Ctrl+Bogus",
		"Ctrl+Control+Space",
		"Shift+Shift+KeyE",
		"Key13",
		"Digit",
		"F13",
		"key e",
	} {
		if _, err := Parse(text); err == nil {
			t.Errorf("%q must fail", text)
		}
	}
}

// Ported from key_chord.rs tests::ctrl_and_control_are_the_same_modifier.
func TestKeychordCtrlAndControlAreTheSameModifier(t *testing.T) {
	keychordAssertSame(t, "Ctrl+Period", "Control+Period")
	keychordAssertSame(t, "ctrl+period", "CONTROL+PERIOD")
}

// Ported from key_chord.rs tests::modifier_order_does_not_matter.
func TestKeychordModifierOrderDoesNotMatter(t *testing.T) {
	keychordAssertSame(t, "Ctrl+Shift+Space", "Shift+Ctrl+Space")
	keychordAssertSame(t, "Ctrl+Alt+Shift+Meta+KeyC", "Meta+Shift+Alt+Ctrl+KeyC")
}

// Ported from key_chord.rs tests::modifier_aliases_unify.
func TestKeychordModifierAliasesUnify(t *testing.T) {
	keychordAssertSame(t, "Alt+Space", "Option+Space")
	keychordAssertSame(t, "Opt+Space", "Option+Space")
	keychordAssertSame(t, "Meta+Space", "Win+Space")
	keychordAssertSame(t, "Meta+Space", "Cmd+Space")
	keychordAssertSame(t, "Meta+Space", "Command+Space")
	keychordAssertSame(t, "Meta+Space", "Super+Space")
}

// Ported from key_chord.rs tests::key_names_cover_letters_digits_function_and_named_keys.
func TestKeychordKeyNamesCoverLettersDigitsFunctionAndNamedKeys(t *testing.T) {
	for _, c := range []struct {
		text string
		want Key
	}{
		{"KeyA", LetterKey('A')},
		{"keyz", LetterKey('Z')},
		{"Digit0", DigitKey('0')},
		{"digit9", DigitKey('9')},
		{"F1", FunctionKey(1)},
		{"f12", FunctionKey(12)},
	} {
		if got := keychordMust(t, c.text).Key; got != c.want {
			t.Errorf("Parse(%q).Key = %+v, want %+v", c.text, got, c.want)
		}
	}
	for _, c := range []struct {
		name string
		want Key
	}{
		{"Space", Space},
		{"Semicolon", Semicolon},
		{"Equal", Equal},
		{"Comma", Comma},
		{"Minus", Minus},
		{"Period", Period},
		{"Slash", Slash},
		{"Backquote", Backquote},
		{"BracketLeft", BracketLeft},
		{"Backslash", Backslash},
		{"BracketRight", BracketRight},
		{"Quote", Quote},
	} {
		for _, text := range []string{c.name, strings.ToUpper(c.name)} {
			if got := keychordMust(t, text).Key; got != c.want {
				t.Errorf("Parse(%q).Key = %+v, want %+v", text, got, c.want)
			}
		}
	}
}

// Ported from key_chord.rs tests::distinct_chords_do_not_conflict.
func TestKeychordDistinctChordsDoNotConflict(t *testing.T) {
	for _, c := range []struct {
		left, right string
		conflict    bool
	}{
		{"Ctrl+Period", "Ctrl+Comma", false},
		{"Ctrl+Space", "Ctrl+Shift+Space", false},
		{"Ctrl+Period", "Control+Period", true},
		{"Ctrl+Shift+KeyE", "shift+ctrl+keye", true},
	} {
		if got := keychordMust(t, c.left).ConflictsWith(keychordMust(t, c.right)); got != c.conflict {
			t.Errorf("%q conflicts with %q = %v, want %v", c.left, c.right, got, c.conflict)
		}
	}
}

// Ported from key_chord.rs tests::a_bare_key_is_a_chord_without_modifiers.
func TestKeychordABareKeyIsAChordWithoutModifiers(t *testing.T) {
	if got := keychordMust(t, "Space").Modifiers; got != (Modifiers{}) {
		t.Errorf("Parse(\"Space\").Modifiers = %+v, want none", got)
	}
	if got := keychordMust(t, "Period").String(); got != "Period" {
		t.Errorf("Parse(\"Period\").String() = %q", got)
	}
}

// Ported from key_chord.rs tests::whitespace_around_the_value_is_ignored.
func TestKeychordWhitespaceAroundTheValueIsIgnored(t *testing.T) {
	keychordAssertSame(t, "  Ctrl+Period  ", "Ctrl+Period")
}

func keychordAssertSame(t *testing.T, left, right string) {
	t.Helper()
	if l, r := keychordMust(t, left), keychordMust(t, right); l != r {
		t.Errorf("Parse(%q) = %+v, Parse(%q) = %+v, want equal", left, l, right, r)
	}
}

// keychordRustTable holds every chord literal of crates/client-core/src/preferences/tests.rs (toggle-hotkey tests), crates/client-core/tests/voice_toggle_hotkey.rs and crates/host-api/tests/voice_toggle_hotkey.rs, then the literals of the key_chord.rs unit tests, then edge cases (Unicode whitespace, Unicode case folding that Rust's ASCII-only matching rejects, F-key number parsing, empty segments). Each row was produced by the Rust KeyChord parser (key_chord.rs at the base commit, compiled with rustc 1.97.1): canonical is Display of the parsed chord, err is Display of the KeyChordError, exactly one is set.
var keychordRustTable = []struct {
	text, canonical, err string
}{
	{"Ctrl+Shift+KeyE", "Ctrl+Shift+KeyE", ""},
	{"Ctrl+Shift+Space", "Ctrl+Shift+Space", ""},
	{"Ctrl+Period", "Ctrl+Period", ""},
	{"Ctrl+Alt+Slash", "Ctrl+Alt+Slash", ""},
	{"Ctrl+", "", "key chord has no main key"},
	{"Ctrl+Alt+Shift", "", "key chord has no main key"},
	{"Ctrl+Banana", "", "unknown key name `Banana`"},
	{"Period+Ctrl", "", "unknown modifier `Period`"},
	{"control+shift+keye", "Ctrl+Shift+KeyE", ""},
	{"Shift+Ctrl+Space", "Ctrl+Shift+Space", ""},
	{"Ctrl+Shift+KeyF", "Ctrl+Shift+KeyF", ""},
	{"Ctrl+Space", "Ctrl+Space", ""},
	{"Ctrl+Alt+Space", "Ctrl+Alt+Space", ""},
	{"Ctrl+F9", "Ctrl+F9", ""},
	{"Ctrl+Shift+F9", "Ctrl+Shift+F9", ""},
	{"Ctrl+Alt+Shift+KeyC", "Ctrl+Alt+Shift+KeyC", ""},
	{"Ctrl+Alt+KeyR", "Ctrl+Alt+KeyR", ""},
	{"control+alt+slash", "Ctrl+Alt+Slash", ""},
	{"shift+ctrl+period", "Ctrl+Shift+Period", ""},
	{"  ", "", "key chord is empty"},
	{"control+period", "Ctrl+Period", ""},
	{"Shift+Space", "Shift+Space", ""},
	{"Alt+Shift+KeyH", "Alt+Shift+KeyH", ""},
	{"Ctrl+Shift+Meta+KeyK", "Ctrl+Shift+Meta+KeyK", ""},
	{"ctrl+shift+keye", "Ctrl+Shift+KeyE", ""},
	{"Ctrl+Shift+KeyJ", "Ctrl+Shift+KeyJ", ""},
	{"Ctrl+Alt+Shift+KeyT", "Ctrl+Alt+Shift+KeyT", ""},
	{" option + control + f8 ", "Ctrl+Alt+F8", ""},
	{"Ctrl+Alt+Shift+KeyR", "Ctrl+Alt+Shift+KeyR", ""},
	{"Ctrl+Alt+F8", "Ctrl+Alt+F8", ""},
	{"control+option+f8", "Ctrl+Alt+F8", ""},
	{"", "", "key chord is empty"},
	{"   ", "", "key chord is empty"},
	{"Alt+Shift+Digit3", "Alt+Shift+Digit3", ""},
	{"Meta+Quote", "Meta+Quote", ""},
	{"Ctrl+Alt+Shift+Meta+Backquote", "Ctrl+Alt+Shift+Meta+Backquote", ""},
	{"F12", "F12", ""},
	{"shift+ctrl+keye", "Ctrl+Shift+KeyE", ""},
	{"CONTROL+PERIOD", "Ctrl+Period", ""},
	{"option+command+semicolon", "Alt+Meta+Semicolon", ""},
	{"Win+Slash", "Meta+Slash", ""},
	{"super+bracketleft", "Meta+BracketLeft", ""},
	{"Ctrl++Space", "", "key chord has no main key"},
	{"+Space", "", "key chord has no main key"},
	{"KeyE+Ctrl", "", "unknown modifier `KeyE`"},
	{"Ctrl+KeyEE", "", "unknown key name `KeyEE`"},
	{"Ctrl+Control+Space", "", "modifier `Control` is repeated"},
	{"Shift+Shift+KeyE", "", "modifier `Shift` is repeated"},
	{"Key13", "", "unknown key name `Key13`"},
	{"Digit", "", "unknown key name `Digit`"},
	{"F13", "", "unknown key name `F13`"},
	{"key e", "", "unknown key name `key e`"},
	{"Control+Period", "Ctrl+Period", ""},
	{"ctrl+period", "Ctrl+Period", ""},
	{"Meta+Shift+Alt+Ctrl+KeyC", "Ctrl+Alt+Shift+Meta+KeyC", ""},
	{"Ctrl+Alt+Shift+Meta+KeyC", "Ctrl+Alt+Shift+Meta+KeyC", ""},
	{"Alt+Space", "Alt+Space", ""},
	{"Option+Space", "Alt+Space", ""},
	{"Opt+Space", "Alt+Space", ""},
	{"Meta+Space", "Meta+Space", ""},
	{"Win+Space", "Meta+Space", ""},
	{"Cmd+Space", "Meta+Space", ""},
	{"Command+Space", "Meta+Space", ""},
	{"Super+Space", "Meta+Space", ""},
	{"KeyA", "KeyA", ""},
	{"keyz", "KeyZ", ""},
	{"Digit0", "Digit0", ""},
	{"digit9", "Digit9", ""},
	{"F1", "F1", ""},
	{"f12", "F12", ""},
	{"Space", "Space", ""},
	{"SEMICOLON", "Semicolon", ""},
	{"Equal", "Equal", ""},
	{"COMMA", "Comma", ""},
	{"Minus", "Minus", ""},
	{"PERIOD", "Period", ""},
	{"Slash", "Slash", ""},
	{"BACKQUOTE", "Backquote", ""},
	{"BracketLeft", "BracketLeft", ""},
	{"BACKSLASH", "Backslash", ""},
	{"BracketRight", "BracketRight", ""},
	{"QUOTE", "Quote", ""},
	{"Ctrl+Comma", "Ctrl+Comma", ""},
	{"Period", "Period", ""},
	{"  Ctrl+Period  ", "Ctrl+Period", ""},
	{"f01", "F1", ""},
	{"F0", "", "unknown key name `F0`"},
	{"f007", "F7", ""},
	{"f256", "", "unknown key name `f256`"},
	{"f-1", "", "unknown key name `f-1`"},
	{"f+1", "", "unknown modifier `f`"},
	{"F", "", "unknown key name `F`"},
	{"fa", "", "unknown key name `fa`"},
	{"\t Ctrl+Period\n", "Ctrl+Period", ""},
	{"\u3000Ctrl+Period\u3000", "Ctrl+Period", ""},
	{"\u0085Ctrl+Period", "Ctrl+Period", ""},
	{"\ufeffCtrl+Period", "", "unknown modifier `\ufeffCtrl`"},
	{"Ctrl+\u00a0Period", "Ctrl+Period", ""},
	{"Ctrl + Shift + KeyE", "Ctrl+Shift+KeyE", ""},
	{"Ctrl+Shift+ctrl+KeyE", "", "modifier `ctrl` is repeated"},
	{"Ctrl+Cmd+Win+KeyA", "", "modifier `Win` is repeated"},
	{"\u212aeyA", "", "unknown key name `\u212aeyA`"},
	{"Ctrl+\u017fpace", "", "unknown key name `\u017fpace`"},
	{"Ctrl+\u212aeyA", "", "unknown key name `\u212aeyA`"},
	{"Ctrl+Key\u00e9", "", "unknown key name `Key\u00e9`"},
	{"Ctrl+Digit\u0661", "", "unknown key name `Digit\u0661`"},
	{"Ctrl+F\u0661", "", "unknown key name `F\u0661`"},
	{"Ctrl+Fn+KeyA", "", "unknown modifier `Fn`"},
	{"Ctrl+Shift", "", "key chord has no main key"},
	{"Shift", "", "key chord has no main key"},
	{"+", "", "key chord has no main key"},
	{"++", "", "key chord has no main key"},
	{"Ctrl+ +KeyA", "", "key chord has no main key"},
	{"CTRL+ALT+SHIFT+META+DIGIT5", "Ctrl+Alt+Shift+Meta+Digit5", ""},
	{"option+KEYQ", "Alt+KeyQ", ""},
	{"KeyA ", "KeyA", ""},
	{"Ctrl+ Space", "Ctrl+Space", ""},
	{"Alt+F10", "Alt+F10", ""},
	{"Ctrl+F11", "Ctrl+F11", ""},
	{"Hyper+KeyA", "", "unknown modifier `Hyper`"},
	{"Ctrl+Equal+Minus", "", "unknown modifier `Equal`"},
	{"Ctrl+Key", "", "unknown key name `Key`"},
	{"Ctrl+Keyab", "", "unknown key name `Keyab`"},
	{"Ctrl+Digit10", "", "unknown key name `Digit10`"},
	{"Ctrl+F1 2", "", "unknown key name `F1 2`"},
}

func TestKeychordMatchesRustOnEveryPreferenceLiteral(t *testing.T) {
	for _, row := range keychordRustTable {
		parsed, err := Parse(row.text)
		switch {
		case row.err != "":
			if err == nil {
				t.Errorf("Parse(%q) = %q, want error %q", row.text, parsed, row.err)
			} else if err.Error() != row.err {
				t.Errorf("Parse(%q) error = %q, want %q", row.text, err.Error(), row.err)
			}
		case err != nil:
			t.Errorf("Parse(%q) error = %v, want %q", row.text, err, row.canonical)
		case parsed.String() != row.canonical:
			t.Errorf("Parse(%q) = %q, want %q", row.text, parsed, row.canonical)
		default:
			// The canonical text is a fixed point, as Display then FromStr is in Rust.
			if again := keychordMust(t, row.canonical); again != parsed {
				t.Errorf("Parse(%q) = %+v, want %+v", row.canonical, again, parsed)
			}
		}
	}
}

func TestKeychordErrorKinds(t *testing.T) {
	for _, c := range []struct {
		text string
		want Error
	}{
		{" ", Error{Kind: ErrorEmpty}},
		{"Ctrl+", Error{Kind: ErrorMissingKey}},
		{"Ctrl+Shift", Error{Kind: ErrorMissingKey}},
		{"Ctrl+Banana", Error{Kind: ErrorUnknownKey, Name: "Banana"}},
		{"Period+Ctrl", Error{Kind: ErrorUnknownModifier, Name: "Period"}},
		{"Ctrl+Control+Space", Error{Kind: ErrorDuplicateModifier, Name: "Control"}},
	} {
		_, err := Parse(c.text)
		var got *Error
		if !errors.As(err, &got) || *got != c.want {
			t.Errorf("Parse(%q) error = %#v, want %#v", c.text, err, c.want)
		}
	}
}
