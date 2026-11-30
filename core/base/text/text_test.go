package text

import (
	"strings"
	"testing"
)

// textPredicateCase is one call of a predicate: fn names the Rust function, and the arguments it does not take are left zero. text.rs has no tests of its own; the cases come from its doc comments, from the literals its callers' tests use, and from the byte-versus-character and invalid UTF-8 edges.
type textPredicateCase struct {
	fn      string
	value   string
	n       int
	m       int
	flag    bool
	allowed []rune
	digits  []int
	want    bool
}

// textInvalidUTF8 holds bytes no Rust &str can hold: a lone continuation byte, a truncated sequence, an overlong encoding and an encoded surrogate.
var textInvalidUTF8 = []string{"\x80", "a\xe4\xb8", "\xc0\xaf", "\xed\xa0\x80", "ok\xff"}

var textPredicateCases = []textPredicateCase{
	// Control characters are general category Cc only.
	{fn: "has_disallowed_control", value: "", want: false},
	{fn: "has_disallowed_control", value: "line\nnext\r\ttab", want: false},
	{fn: "has_disallowed_control", value: "nul\x00", want: true},
	{fn: "has_disallowed_control", value: "del\x7f", want: true},
	{fn: "has_disallowed_control", value: "nel\u0085", want: true},
	{fn: "has_disallowed_control", value: "c1\u009f", want: true},
	{fn: "has_disallowed_control", value: "nbsp\u00a0", want: false},
	{fn: "has_disallowed_control", value: "zwsp\u200b", want: false},
	{fn: "has_disallowed_control", value: "ls\u2028", want: false},
	{fn: "has_disallowed_control", value: "bom\ufeff", want: false},
	{fn: "has_disallowed_control", value: "\x1b[31m", want: true},
	{fn: "has_disallowed_control_with_options", value: "a\nb", flag: false, want: true},
	{fn: "has_disallowed_control_with_options", value: "a\tb", flag: false, want: true},
	{fn: "has_disallowed_control_with_options", value: "a b", flag: false, want: false},
	{fn: "has_disallowed_control_with_options", value: "a\nb", flag: true, want: false},
	{fn: "has_disallowed_control_with_options", value: "a\x0bb", flag: true, want: true},
	{fn: "has_disallowed_control_with_allowed", value: "a\x00b", allowed: []rune{0}, want: false},
	{fn: "has_disallowed_control_with_allowed", value: "a\nb", allowed: []rune{'\r'}, want: true},
	{fn: "has_disallowed_control_with_allowed", value: "a\nb", allowed: nil, want: true},
	{fn: "has_disallowed_control_with_line_breaks", value: "a\r\nb", want: false},
	{fn: "has_disallowed_control_with_line_breaks", value: "a\tb", want: true},

	// Byte bounds count UTF-8 bytes: "中文" is 6 bytes and 2 characters.
	{fn: "is_bounded_text", value: "", n: 0, want: true},
	{fn: "is_bounded_text", value: "abc", n: 3, want: true},
	{fn: "is_bounded_text", value: "abcd", n: 3, want: false},
	{fn: "is_bounded_text", value: "中文", n: 6, want: true},
	{fn: "is_bounded_text", value: "中文", n: 5, want: false},
	{fn: "is_bounded_text", value: "a\nb", n: 10, want: false},
	{fn: "is_bounded_text", value: "a\tb", n: 10, want: false},
	{fn: "is_bounded_text", value: "😀", n: 4, want: true},
	{fn: "is_bounded_text", value: "😀", n: 3, want: false},
	{fn: "is_bounded_text", value: "abc", n: -1, want: false},
	{fn: "is_bounded_text_with_options", value: "a\nb", n: 3, flag: true, want: true},
	{fn: "is_bounded_text_with_options", value: "a\nb", n: 2, flag: true, want: false},
	{fn: "is_bounded_text_with_options", value: "a\nb", n: 3, flag: false, want: false},
	{fn: "is_bounded_text_with_options", value: "a\x00b", n: 3, flag: true, want: false},
	{fn: "is_bounded_text_with_chars", value: "中文", n: 6, m: 2, want: true},
	{fn: "is_bounded_text_with_chars", value: "中文", n: 6, m: 1, want: false},
	{fn: "is_bounded_text_with_chars", value: "中文", n: 5, m: 2, want: false},
	{fn: "is_bounded_text_with_chars", value: "a\u0301", n: 3, m: 2, want: true},
	{fn: "is_bounded_text_with_chars", value: "a\u0301", n: 3, m: 1, want: false},
	{fn: "is_bounded_text_with_chars", value: "a\x01", n: 9, m: 9, want: false},

	// UTF-16 bounds: a supplementary-plane character is two units.
	{fn: "is_bounded_utf16", value: "", n: 0, want: true},
	{fn: "is_bounded_utf16", value: "abc", n: 3, want: true},
	{fn: "is_bounded_utf16", value: "abc", n: 2, want: false},
	{fn: "is_bounded_utf16", value: "中文", n: 2, want: true},
	{fn: "is_bounded_utf16", value: "😀", n: 2, want: true},
	{fn: "is_bounded_utf16", value: "😀", n: 1, want: false},
	{fn: "is_bounded_utf16", value: "a\x00\n", n: 3, want: true},

	{fn: "is_ascii_hex", value: "0aF9", n: 4, want: true},
	{fn: "is_ascii_hex", value: "0aF9", n: 3, want: false},
	{fn: "is_ascii_hex", value: "0aG9", n: 4, want: false},
	{fn: "is_ascii_hex", value: "", n: 0, want: true},
	{fn: "is_ascii_hex", value: "ａ", n: 3, want: false},
	{fn: "is_hex_color", value: "#a1B2c3", digits: []int{6}, want: true},
	{fn: "is_hex_color", value: "#abc", digits: []int{6}, want: false},
	{fn: "is_hex_color", value: "#abc", digits: []int{3, 6}, want: true},
	{fn: "is_hex_color", value: "#abcdef80", digits: []int{6, 8}, want: true},
	{fn: "is_hex_color", value: "abcdef", digits: []int{6}, want: false},
	{fn: "is_hex_color", value: "#ghijkl", digits: []int{6}, want: false},
	{fn: "is_hex_color", value: "#", digits: []int{0}, want: true},
	{fn: "is_hex_color", value: "##abcde", digits: []int{6}, want: false},
	{fn: "is_ascii_digits", value: "0123456789", want: true},
	{fn: "is_ascii_digits", value: "", want: false},
	{fn: "is_ascii_digits", value: "12a", want: false},
	{fn: "is_ascii_digits", value: "١٢", want: false},
	{fn: "is_ascii_alphabetic", value: "abcXYZ", want: true},
	{fn: "is_ascii_alphabetic", value: "", want: true},
	{fn: "is_ascii_alphabetic", value: "ab1", want: false},
	{fn: "is_ascii_alphabetic", value: "é", want: false},
	{fn: "is_ascii_graphic", value: "!~azAZ09", want: true},
	{fn: "is_ascii_graphic", value: "", want: true},
	{fn: "is_ascii_graphic", value: "a b", want: false},
	{fn: "is_ascii_graphic", value: "a\x7f", want: false},
	{fn: "is_ascii_lowercase", value: "abc", want: true},
	{fn: "is_ascii_lowercase", value: "", want: true},
	{fn: "is_ascii_lowercase", value: "aBc", want: false},
	{fn: "is_ascii_alphanumeric_dash", value: "a-B-3", want: true},
	{fn: "is_ascii_alphanumeric_dash", value: "a_b", want: false},
	{fn: "is_ascii_alphanumeric_dash", value: "", want: true},
	{fn: "is_ascii_identifier", value: "a-B_3", want: true},
	{fn: "is_ascii_identifier", value: "a.b", want: false},
	{fn: "is_ascii_identifier", value: "", want: true},
	{fn: "is_bounded_ascii_identifier", value: "", n: 10, want: false},
	{fn: "is_bounded_ascii_identifier", value: "abc_1", n: 5, want: true},
	{fn: "is_bounded_ascii_identifier", value: "abc_12", n: 5, want: false},
	{fn: "is_bounded_ascii_identifier", value: "a b", n: 5, want: false},
	{fn: "is_ascii_identifier_with_dots", value: "Com.Example-a_b", want: true},
	{fn: "is_ascii_identifier_with_dots", value: "a/b", want: false},
	{fn: "is_ascii_identifier_with_dots", value: "", want: true},
	{fn: "is_ascii_lowercase_identifier_with_dots", value: "com.example-a_b9", want: true},
	{fn: "is_ascii_lowercase_identifier_with_dots", value: "Com.example", want: false},
	{fn: "is_ascii_lowercase_identifier_with_dots", value: "", want: true},
	{fn: "is_lower_hex", value: "0123456789abcdef", n: 16, want: true},
	{fn: "is_lower_hex", value: "0123456789ABCDEF", n: 16, want: false},
	{fn: "is_lower_hex", value: "abc", n: 4, want: false},
	{fn: "is_lower_hex", value: "", n: 0, want: true},

	// Character bounds count Unicode scalar values, not bytes or UTF-16 units.
	{fn: "is_bounded_chars", value: "中文", n: 2, want: true},
	{fn: "is_bounded_chars", value: "中文", n: 1, want: false},
	{fn: "is_bounded_chars", value: "😀😀", n: 2, want: true},
	{fn: "is_bounded_chars", value: "a\nb", n: 5, want: false},
	{fn: "is_bounded_chars", value: "", n: 0, want: true},
	{fn: "is_bounded_chars_with_options", value: "a\nb", n: 3, flag: true, want: true},
	{fn: "is_bounded_chars_with_options", value: "a\nb", n: 2, flag: true, want: false},
	{fn: "is_bounded_chars_with_options", value: "a\nb", n: 3, flag: false, want: false},
	{fn: "is_bounded_chars_without_nul", value: "中文\n\t\x01", n: 5, want: true},
	{fn: "is_bounded_chars_without_nul", value: "中文", n: 1, want: false},
	{fn: "is_bounded_chars_without_nul", value: "a\x00", n: 5, want: false},
	{fn: "is_bounded_chars_without_nul", value: "", n: 0, want: true},

	// Folder names of skins and plugin packs; the preferences tests use "custom/../escape", "custom/a\\b" and "custom/" as unsafe ids.
	{fn: "safe_id", value: "", want: false},
	{fn: "safe_id", value: "a", want: true},
	{fn: "safe_id", value: "0default", want: true},
	{fn: "safe_id", value: "my-skin_v1.2", want: true},
	{fn: "safe_id", value: "-skin", want: false},
	{fn: "safe_id", value: ".hidden", want: false},
	{fn: "safe_id", value: "_skin", want: false},
	// The first byte passes the alphanumeric test but must also pass the lowercase identifier test that covers every byte.
	{fn: "safe_id", value: "Upper", want: false},
	{fn: "safe_id", value: "aUpper", want: false},
	{fn: "safe_id", value: "..", want: false},
	{fn: "safe_id", value: "a..", want: true},
	{fn: "safe_id", value: "custom/../escape", want: false},
	{fn: "safe_id", value: "custom/a\\b", want: false},
	{fn: "safe_id", value: "custom/", want: false},
	{fn: "safe_id", value: "皮肤", want: false},
	{fn: "safe_id", value: strings.Repeat("a", 64), want: true},
	{fn: "safe_id", value: strings.Repeat("a", 65), want: false},
}

func textEvaluate(t *testing.T, c textPredicateCase) bool {
	t.Helper()
	switch c.fn {
	case "has_disallowed_control":
		return HasDisallowedControl(c.value)
	case "has_disallowed_control_with_options":
		return HasDisallowedControlWithOptions(c.value, c.flag)
	case "has_disallowed_control_with_allowed":
		return HasDisallowedControlWithAllowed(c.value, c.allowed)
	case "has_disallowed_control_with_line_breaks":
		return HasDisallowedControlWithLineBreaks(c.value)
	case "is_bounded_text":
		return IsBoundedText(c.value, c.n)
	case "is_bounded_text_with_options":
		return IsBoundedTextWithOptions(c.value, c.n, c.flag)
	case "is_bounded_text_with_chars":
		return IsBoundedTextWithChars(c.value, c.n, c.m)
	case "is_bounded_utf16":
		return IsBoundedUTF16(c.value, c.n)
	case "is_ascii_hex":
		return IsASCIIHex(c.value, c.n)
	case "is_hex_color":
		return IsHexColor(c.value, c.digits)
	case "is_ascii_digits":
		return IsASCIIDigits(c.value)
	case "is_ascii_alphabetic":
		return IsASCIIAlphabetic(c.value)
	case "is_ascii_graphic":
		return IsASCIIGraphic(c.value)
	case "is_ascii_lowercase":
		return IsASCIILowercase(c.value)
	case "is_ascii_alphanumeric_dash":
		return IsASCIIAlphanumericDash(c.value)
	case "is_ascii_identifier":
		return IsASCIIIdentifier(c.value)
	case "is_bounded_ascii_identifier":
		return IsBoundedASCIIIdentifier(c.value, c.n)
	case "is_ascii_identifier_with_dots":
		return IsASCIIIdentifierWithDots(c.value)
	case "is_ascii_lowercase_identifier_with_dots":
		return IsASCIILowercaseIdentifierWithDots(c.value)
	case "is_lower_hex":
		return IsLowerHex(c.value, c.n)
	case "is_bounded_chars":
		return IsBoundedChars(c.value, c.n)
	case "is_bounded_chars_with_options":
		return IsBoundedCharsWithOptions(c.value, c.n, c.flag)
	case "is_bounded_chars_without_nul":
		return IsBoundedCharsWithoutNUL(c.value, c.n)
	case "safe_id":
		return SafeID(c.value)
	}
	t.Fatalf("unknown predicate %q", c.fn)
	return false
}

func TestTextPredicates(t *testing.T) {
	for _, c := range textPredicateCases {
		if got := textEvaluate(t, c); got != c.want {
			t.Errorf("%s(%q, n=%d, m=%d, flag=%v, allowed=%q, digits=%v) = %v, want %v", c.fn, c.value, c.n, c.m, c.flag, c.allowed, c.digits, got, c.want)
		}
	}
}

// TestTextControlMatchesRustIsControl pins the control set to Rust's char::is_control, general category Cc, over the whole Latin-1 range and the format and separator characters just outside it.
func TestTextControlMatchesRustIsControl(t *testing.T) {
	for c := rune(0); c <= 0x2ffff; c++ {
		if c >= 0xd800 && c <= 0xdfff {
			continue
		}
		cc := c <= 0x1f || (c >= 0x7f && c <= 0x9f)
		if got := HasDisallowedControlWithAllowed(string(c), nil); got != cc {
			t.Fatalf("U+%04X: disallowed = %v, want %v", c, got, cc)
		}
	}
}

// TestTextInvalidUTF8IsRejected pins the Go-only rule for strings no Rust &str can hold: every bound fails and every control check reports a disallowed character.
func TestTextInvalidUTF8IsRejected(t *testing.T) {
	for _, value := range textInvalidUTF8 {
		checks := map[string]bool{
			"HasDisallowedControl":               HasDisallowedControl(value),
			"HasDisallowedControlWithOptions":    HasDisallowedControlWithOptions(value, true),
			"HasDisallowedControlWithAllowed":    HasDisallowedControlWithAllowed(value, []rune{0xfffd}),
			"HasDisallowedControlWithLineBreaks": HasDisallowedControlWithLineBreaks(value),
			"!IsBoundedText":                     !IsBoundedText(value, 100),
			"!IsBoundedTextWithOptions":          !IsBoundedTextWithOptions(value, 100, true),
			"!IsBoundedTextWithChars":            !IsBoundedTextWithChars(value, 100, 100),
			"!IsBoundedUTF16":                    !IsBoundedUTF16(value, 100),
			"!IsASCIIHex":                        !IsASCIIHex(value, len(value)),
			"!IsHexColor":                        !IsHexColor("#"+value, []int{len(value)}),
			"!IsASCIIDigits":                     !IsASCIIDigits(value),
			"!IsASCIIAlphabetic":                 !IsASCIIAlphabetic(value),
			"!IsASCIIGraphic":                    !IsASCIIGraphic(value),
			"!IsASCIILowercase":                  !IsASCIILowercase(value),
			"!IsASCIIAlphanumericDash":           !IsASCIIAlphanumericDash(value),
			"!IsASCIIIdentifier":                 !IsASCIIIdentifier(value),
			"!IsBoundedASCIIIdentifier":          !IsBoundedASCIIIdentifier(value, 100),
			"!IsASCIIIdentifierWithDots":         !IsASCIIIdentifierWithDots(value),
			"!IsASCIILowercaseIdentifierWith...": !IsASCIILowercaseIdentifierWithDots(value),
			"!IsLowerHex":                        !IsLowerHex(value, len(value)),
			"!IsBoundedChars":                    !IsBoundedChars(value, 100),
			"!IsBoundedCharsWithOptions":         !IsBoundedCharsWithOptions(value, 100, true),
			"!IsBoundedCharsWithoutNUL":          !IsBoundedCharsWithoutNUL(value, 100),
			"!SafeID":                            !SafeID(value),
		}
		for name, ok := range checks {
			if !ok {
				t.Errorf("%s accepted invalid UTF-8 %q", name, value)
			}
		}
	}
}

func TestTextTrimUIWhitespace(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"  name  ", "name"},
		{"\t\n\v\f\rname\r\n", "name"},
		{"\u00a0\u1680\u2000\u200a\u2028\u2029\u202f\u205f\u3000\ufeffname\ufeff\u3000", "name"},
		// U+0085 is whitespace to Rust's char::is_whitespace but not to JavaScript's trim, so it stays.
		{"\u0085name\u0085", "\u0085name\u0085"},
		// Zero-width space and U+180E are not whitespace to JavaScript's trim.
		{"\u200bname\u180e", "\u200bname\u180e"},
		{"  中 文  ", "中 文"},
		{"\u3000\u3000", ""},
		// Invalid UTF-8 is not whitespace: trimming stops at it.
		{" \xff name \x80 ", "\xff name \x80"},
	}
	for _, c := range cases {
		if got := TrimUIWhitespace(c.in); got != c.want {
			t.Errorf("TrimUIWhitespace(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTextASCIIURIUnreserved(t *testing.T) {
	for b := 0; b < 256; b++ {
		want := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '-' || b == '.' || b == '_' || b == '~'
		if got := IsASCIIURIUnreserved(byte(b)); got != want {
			t.Errorf("IsASCIIURIUnreserved(0x%02x) = %v, want %v", b, got, want)
		}
	}
}
