// Package text is the Go port of the shared text predicates of crates/engine-runtime/src/text.rs (moved there from crates/client-base/src/text.rs), the checks every input boundary of the client core runs on user text.
//
// Rust takes &str, which is always valid UTF-8; a byte length is len(value), a character is a Unicode scalar value and a control character is one of general category Cc (U+0000 to U+001F and U+007F to U+009F, what Rust's char::is_control and Go's unicode.IsControl both test). A Go string may hold invalid UTF-8, which no Rust caller can ever pass, so every predicate here rejects it: the IsBounded* predicates return false and the HasDisallowedControl* predicates return true. The ASCII predicates reject it without a separate check because an invalid sequence always holds a byte of 0x80 or above.
package text

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// TrimUIWhitespace trims leading and trailing whitespace the way the settings UI's JavaScript trim does: the BOM is whitespace and U+0085 is not. Invalid UTF-8 is not whitespace, so trimming stops at it and leaves it in place.
func TrimUIWhitespace(value string) string {
	return strings.TrimFunc(value, isUIWhitespace)
}

func isUIWhitespace(c rune) bool {
	switch {
	case c >= '\u0009' && c <= '\u000d', c >= '\u2000' && c <= '\u200a':
		return true
	}
	switch c {
	case ' ', '\u00a0', '\u1680', '\u2028', '\u2029', '\u202f', '\u205f', '\u3000', '\ufeff':
		return true
	}
	return false
}

// HasDisallowedControl reports whether value contains a control character other than the line-oriented controls (line feed, carriage return, tab) that multi-line text fields accept.
func HasDisallowedControl(value string) bool {
	return HasDisallowedControlWithOptions(value, true)
}

// HasDisallowedControlWithOptions reports whether value contains a disallowed control character; allowWhitespace admits line feed, carriage return and tab.
func HasDisallowedControlWithOptions(value string, allowWhitespace bool) bool {
	if allowWhitespace {
		return HasDisallowedControlWithAllowed(value, []rune{'\n', '\r', '\t'})
	}
	return HasDisallowedControlWithAllowed(value, nil)
}

// HasDisallowedControlWithAllowed reports whether value contains a control character outside allowed. Invalid UTF-8 counts as disallowed.
func HasDisallowedControlWithAllowed(value string, allowed []rune) bool {
	if !utf8.ValidString(value) {
		return true
	}
	for _, c := range value {
		if unicode.IsControl(c) && !slices.Contains(allowed, c) {
			return true
		}
	}
	return false
}

// HasDisallowedControlWithLineBreaks reports whether value contains a control character other than line feed or carriage return.
func HasDisallowedControlWithLineBreaks(value string) bool {
	return HasDisallowedControlWithAllowed(value, []rune{'\n', '\r'})
}

// IsBoundedText reports whether a single-line field fits maximumBytes UTF-8 bytes and contains no control character.
func IsBoundedText(value string, maximumBytes int) bool {
	return IsBoundedTextWithOptions(value, maximumBytes, false)
}

// IsBoundedTextWithOptions reports whether value fits maximumBytes UTF-8 bytes and contains no control character outside the selected whitespace policy.
func IsBoundedTextWithOptions(value string, maximumBytes int, allowWhitespace bool) bool {
	return len(value) <= maximumBytes && !HasDisallowedControlWithOptions(value, allowWhitespace)
}

// IsBoundedTextWithChars reports whether value fits both maximumBytes UTF-8 bytes and maximumCharacters Unicode scalar values and contains no control character.
func IsBoundedTextWithChars(value string, maximumBytes, maximumCharacters int) bool {
	return IsBoundedText(value, maximumBytes) && utf8.RuneCountInString(value) <= maximumCharacters
}

// IsBoundedUTF16 reports whether value fits maximumUnits UTF-16 code units. Invalid UTF-8 does not fit.
func IsBoundedUTF16(value string, maximumUnits int) bool {
	if !utf8.ValidString(value) {
		return false
	}
	units := 0
	for _, c := range value {
		units += utf16.RuneLen(c)
	}
	return units <= maximumUnits
}

// IsASCIIHex reports whether value is exactly length bytes of ASCII hexadecimal digits of either case.
func IsASCIIHex(value string, length int) bool {
	return len(value) == length && allBytes(value, isASCIIHexDigit)
}

// IsHexColor reports whether value is '#' followed by ASCII hexadecimal digits whose count is one of digits.
func IsHexColor(value string, digits []int) bool {
	hex, ok := strings.CutPrefix(value, "#")
	return ok && slices.Contains(digits, len(hex)) && allBytes(hex, isASCIIHexDigit)
}

// IsASCIIDigits reports whether value is a non-empty string of ASCII digits.
func IsASCIIDigits(value string) bool {
	return value != "" && allBytes(value, isASCIIDigit)
}

// IsASCIIAlphabetic reports whether value contains only ASCII letters; the empty string does.
func IsASCIIAlphabetic(value string) bool {
	return allBytes(value, isASCIIAlphabetic)
}

// IsASCIIGraphic reports whether value contains only visible ASCII characters (U+0021 through U+007E); the empty string does.
func IsASCIIGraphic(value string) bool {
	return allBytes(value, func(b byte) bool { return b >= 33 && b <= 126 })
}

// IsASCIILowercase reports whether value contains only lowercase ASCII letters; the empty string does.
func IsASCIILowercase(value string) bool {
	return allBytes(value, isASCIILowercase)
}

// IsASCIIAlphanumericDash reports whether value contains only ASCII letters, digits and dashes; the empty string does.
func IsASCIIAlphanumericDash(value string) bool {
	return allBytes(value, func(b byte) bool { return isASCIIAlphanumeric(b) || b == '-' })
}

// IsASCIIIdentifier reports whether value contains only ASCII letters, digits, dashes and underscores; the empty string does.
func IsASCIIIdentifier(value string) bool {
	return allBytes(value, func(b byte) bool { return isASCIIAlphanumeric(b) || b == '-' || b == '_' })
}

// IsBoundedASCIIIdentifier reports whether value is a non-empty ASCII identifier of at most maximumBytes bytes.
func IsBoundedASCIIIdentifier(value string, maximumBytes int) bool {
	return value != "" && len(value) <= maximumBytes && IsASCIIIdentifier(value)
}

// IsASCIIIdentifierWithDots reports whether value contains only ASCII letters, digits, dots, dashes and underscores; the empty string does.
func IsASCIIIdentifierWithDots(value string) bool {
	return allBytes(value, func(b byte) bool {
		return isASCIIAlphanumeric(b) || b == '.' || b == '-' || b == '_'
	})
}

// IsASCIILowercaseIdentifierWithDots reports whether value contains only lowercase ASCII letters, digits, dots, dashes and underscores; the empty string does.
func IsASCIILowercaseIdentifierWithDots(value string) bool {
	return allBytes(value, func(b byte) bool {
		return isASCIILowercase(b) || isASCIIDigit(b) || b == '.' || b == '-' || b == '_'
	})
}

// IsLowerHex reports whether value is exactly length bytes of lowercase ASCII hexadecimal digits.
func IsLowerHex(value string, length int) bool {
	return len(value) == length && allBytes(value, func(b byte) bool { return isASCIIDigit(b) || (b >= 'a' && b <= 'f') })
}

// IsBoundedChars reports whether a single-line field fits maximumCharacters Unicode scalar values and contains no control character.
func IsBoundedChars(value string, maximumCharacters int) bool {
	return IsBoundedCharsWithOptions(value, maximumCharacters, false)
}

// IsBoundedCharsWithOptions reports whether value fits maximumCharacters Unicode scalar values and contains no control character outside the selected whitespace policy.
func IsBoundedCharsWithOptions(value string, maximumCharacters int, allowWhitespace bool) bool {
	return utf8.RuneCountInString(value) <= maximumCharacters && !HasDisallowedControlWithOptions(value, allowWhitespace)
}

// IsBoundedCharsWithoutNUL reports whether value fits maximumCharacters Unicode scalar values and contains no NUL character. Invalid UTF-8 does not fit.
func IsBoundedCharsWithoutNUL(value string, maximumCharacters int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= maximumCharacters && !strings.ContainsRune(value, 0)
}

// IsASCIIURIUnreserved reports whether b is an RFC 3986 unreserved character.
func IsASCIIURIUnreserved(b byte) bool {
	return isASCIIAlphanumeric(b) || b == '-' || b == '.' || b == '_' || b == '~'
}

// SafeID reports whether id has the shape of a skin or plugin pack folder name: 1 to 64 bytes, an ASCII letter or digit first, and lowercase ASCII identifier characters or dots after it.
func SafeID(id string) bool {
	return id != "" && len(id) <= 64 && isASCIIAlphanumeric(id[0]) && IsASCIILowercaseIdentifierWithDots(id)
}

func allBytes(value string, accept func(byte) bool) bool {
	for i := 0; i < len(value); i++ {
		if !accept(value[i]) {
			return false
		}
	}
	return true
}

func isASCIIDigit(b byte) bool { return b >= '0' && b <= '9' }

func isASCIILowercase(b byte) bool { return b >= 'a' && b <= 'z' }

func isASCIIAlphabetic(b byte) bool { return isASCIILowercase(b) || (b >= 'A' && b <= 'Z') }

func isASCIIAlphanumeric(b byte) bool { return isASCIIAlphabetic(b) || isASCIIDigit(b) }

func isASCIIHexDigit(b byte) bool {
	return isASCIIDigit(b) || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}
