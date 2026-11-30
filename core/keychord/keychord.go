// Package keychord is the Go port of crates/client-core/src/key_chord.rs: the shared contract for rebindable toggle hotkeys, a set of modifiers plus one main key.
//
// The spelling follows the legacy Windows v0.11.1 contract (engine/contracts/key_chord.h and input_state_shortcuts.h): "Ctrl+Shift+KeyE", "Ctrl+Shift+Space", "Ctrl+Period", with main keys KeyA to KeyZ, Digit0 to Digit9, F1 to F12 and twelve named keys. Parsing is wider than the legacy one: key and modifier names are ASCII case-insensitive, modifiers compare as a set, and Ctrl/Control, Alt/Option/Opt and Meta/Win/Cmd/Command/Super are aliases. Formatting always produces the one canonical spelling, so conflict checks reduce to equality.
package keychord

import (
	"strconv"
	"strings"
)

// KeyKind is the variant of a main key, mirroring the Rust ChordKey enum.
type KeyKind uint8

const (
	// KindLetter is a letter key, canonical KeyA to KeyZ; Key.Code holds the uppercase ASCII letter.
	KindLetter KeyKind = iota + 1
	// KindDigit is a main-keyboard digit key, canonical Digit0 to Digit9; Key.Code holds the ASCII digit.
	KindDigit
	// KindFunction is a function key, canonical F1 to F12; Key.Code holds the number 1 to 12.
	KindFunction
	KindSpace
	KindSemicolon
	KindEqual
	KindComma
	KindMinus
	KindPeriod
	KindSlash
	KindBackquote
	KindBracketLeft
	KindBackslash
	KindBracketRight
	KindQuote
)

// Key is the main key of a chord: the one non-modifier key that is pressed. It is comparable, so == is the Rust PartialEq. Code is only meaningful for KindLetter, KindDigit and KindFunction and is zero for the named keys.
type Key struct {
	Kind KeyKind
	Code byte
}

// LetterKey returns the letter key for an uppercase ASCII letter, like Rust's ChordKey::Letter, which by the Windows virtual-key convention only stores uppercase.
func LetterKey(letter byte) Key { return Key{Kind: KindLetter, Code: letter} }

// DigitKey returns the main-keyboard digit key for an ASCII digit, like Rust's ChordKey::Digit.
func DigitKey(digit byte) Key { return Key{Kind: KindDigit, Code: digit} }

// FunctionKey returns the function key F<number>, like Rust's ChordKey::Function.
func FunctionKey(number uint8) Key { return Key{Kind: KindFunction, Code: number} }

// The twelve named keys.
var (
	Space        = Key{Kind: KindSpace}
	Semicolon    = Key{Kind: KindSemicolon}
	Equal        = Key{Kind: KindEqual}
	Comma        = Key{Kind: KindComma}
	Minus        = Key{Kind: KindMinus}
	Period       = Key{Kind: KindPeriod}
	Slash        = Key{Kind: KindSlash}
	Backquote    = Key{Kind: KindBackquote}
	BracketLeft  = Key{Kind: KindBracketLeft}
	Backslash    = Key{Kind: KindBackslash}
	BracketRight = Key{Kind: KindBracketRight}
	Quote        = Key{Kind: KindQuote}
)

// namedKeys are the canonical names of the twelve named keys, in the order of the legacy NamedKeys[] and of Rust's NAMED_KEYS.
var namedKeys = [12]struct {
	name string
	key  Key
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
}

// parseKeyName recognises a key name ASCII case-insensitively; an unknown name returns false. Whether the name is a modifier is ruled out by the caller first.
func parseKeyName(name string) (Key, bool) {
	lower := asciiLower(name)
	if len(lower) == 4 && strings.HasPrefix(lower, "key") {
		if letter := lower[3]; letter >= 'a' && letter <= 'z' {
			return LetterKey(letter - 'a' + 'A'), true
		}
	}
	if len(lower) == 6 && strings.HasPrefix(lower, "digit") {
		if digit := lower[5]; digit >= '0' && digit <= '9' {
			return DigitKey(digit), true
		}
	}
	// Rust parses the rest as u8: ASCII decimal digits only (leading zeros allowed), at most 255. strconv.ParseUint with base 10 accepts exactly that set apart from Rust's optional leading '+', which never reaches here because '+' separates segments.
	if number, found := strings.CutPrefix(lower, "f"); found {
		if value, err := strconv.ParseUint(number, 10, 8); err == nil && value >= 1 && value <= 12 {
			return FunctionKey(uint8(value)), true
		}
	}
	for _, named := range namedKeys {
		if asciiLower(named.name) == lower {
			return named.key, true
		}
	}
	return Key{}, false
}

// String returns the canonical name of the key, like Rust's Display for ChordKey.
func (k Key) String() string {
	switch k.Kind {
	case KindLetter:
		return "Key" + string(rune(k.Code))
	case KindDigit:
		return "Digit" + string(rune(k.Code))
	case KindFunction:
		return "F" + strconv.FormatUint(uint64(k.Code), 10)
	}
	for _, named := range namedKeys {
		if named.key == k {
			return named.name
		}
	}
	// Rust's enum cannot hold any other value and its Display unwraps the lookup; a zero or out-of-range Go Key is a programming error in the same way.
	panic("keychord: invalid key kind " + strconv.Itoa(int(k.Kind)))
}

// Modifiers is the modifier set of a chord. Members have no left or right side: Ctrl matches both Ctrl keys. Meta is the neutral name for each platform's logo key: Command on macOS, Win on Windows, Super on Linux.
type Modifiers struct {
	Ctrl  bool
	Alt   bool
	Shift bool
	Meta  bool
}

// modifierSlot returns the member a modifier name sets; aliases are unified here, so a repeat is judged by member.
func modifierSlot(name string) func(*Modifiers) *bool {
	switch asciiLower(name) {
	case "ctrl", "control":
		return func(m *Modifiers) *bool { return &m.Ctrl }
	case "alt", "option", "opt":
		return func(m *Modifiers) *bool { return &m.Alt }
	case "shift":
		return func(m *Modifiers) *bool { return &m.Shift }
	case "meta", "win", "cmd", "command", "super":
		return func(m *Modifiers) *bool { return &m.Meta }
	}
	return nil
}

// Chord is a complete shortcut: some modifiers plus one main key. Equality is the whole conflict semantics: parsing has already normalised modifiers into a set and key names into their canonical form, so two spellings of the same keys parse to the same value.
type Chord struct {
	Key       Key
	Modifiers Modifiers
}

// ConflictsWith reports whether two chords conflict, which is equality; it is the named entry point the conflict table calls.
func (c Chord) ConflictsWith(other Chord) bool {
	return c == other
}

// ErrorKind is the variant of a parse failure, mirroring the Rust KeyChordError enum.
type ErrorKind uint8

const (
	ErrorEmpty ErrorKind = iota + 1
	ErrorMissingKey
	ErrorUnknownKey
	ErrorUnknownModifier
	ErrorDuplicateModifier
)

// Error is why Parse failed. Name carries the offending segment for ErrorUnknownKey, ErrorUnknownModifier and ErrorDuplicateModifier and is empty otherwise. Error() returns the same text as Rust's Display for KeyChordError.
type Error struct {
	Kind ErrorKind
	Name string
}

func (e *Error) Error() string {
	switch e.Kind {
	case ErrorEmpty:
		return "key chord is empty"
	case ErrorMissingKey:
		return "key chord has no main key"
	case ErrorUnknownKey:
		return "unknown key name `" + e.Name + "`"
	case ErrorUnknownModifier:
		return "unknown modifier `" + e.Name + "`"
	case ErrorDuplicateModifier:
		return "modifier `" + e.Name + "` is repeated"
	}
	return "invalid key chord error kind " + strconv.Itoa(int(e.Kind))
}

// Parse reads "modifier+...+key", segments separated by '+', surrounding whitespace ignored, like Rust's FromStr for KeyChord. An empty string is not a chord: "unbound" in the preferences is checked for by the caller before parsing.
//
// Whitespace is what Rust's str::trim removes, the Unicode White_Space property, which is also what strings.TrimSpace removes.
func Parse(text string) (Chord, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Chord{}, &Error{Kind: ErrorEmpty}
	}
	segments := strings.Split(text, "+")
	keyText := strings.TrimSpace(segments[len(segments)-1])
	if keyText == "" {
		return Chord{}, &Error{Kind: ErrorMissingKey}
	}
	var modifiers Modifiers
	for _, segment := range segments[:len(segments)-1] {
		name := strings.TrimSpace(segment)
		if name == "" {
			return Chord{}, &Error{Kind: ErrorMissingKey}
		}
		slot := modifierSlot(name)
		if slot == nil {
			return Chord{}, &Error{Kind: ErrorUnknownModifier, Name: name}
		}
		flag := slot(&modifiers)
		if *flag {
			return Chord{}, &Error{Kind: ErrorDuplicateModifier, Name: name}
		}
		*flag = true
	}
	if modifierSlot(keyText) != nil {
		return Chord{}, &Error{Kind: ErrorMissingKey}
	}
	key, ok := parseKeyName(keyText)
	if !ok {
		return Chord{}, &Error{Kind: ErrorUnknownKey, Name: keyText}
	}
	return Chord{Key: key, Modifiers: modifiers}, nil
}

// String returns the canonical spelling, like Rust's Display for KeyChord: modifiers in the fixed order Ctrl, Alt, Shift, Meta, then the key's canonical name.
func (c Chord) String() string {
	var b strings.Builder
	if c.Modifiers.Ctrl {
		b.WriteString("Ctrl+")
	}
	if c.Modifiers.Alt {
		b.WriteString("Alt+")
	}
	if c.Modifiers.Shift {
		b.WriteString("Shift+")
	}
	if c.Modifiers.Meta {
		b.WriteString("Meta+")
	}
	b.WriteString(c.Key.String())
	return b.String()
}

// asciiLower lowercases ASCII letters only and leaves every other byte alone, like Rust's str::to_ascii_lowercase. strings.ToLower and strings.EqualFold use Unicode case folding, which would accept spellings Rust rejects (for example U+212A KELVIN SIGN folds to k and U+017F LONG S to s).
func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'A' && b[j] <= 'Z' {
					b[j] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}
