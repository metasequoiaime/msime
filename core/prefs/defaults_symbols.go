package prefs

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// The touch keyboard symbol lists of Preferences: the quick punctuation symbols and the nine-key sidebar tables (preferences.rs:3176-3250).
//
// Grapheme clusters are counted with github.com/rivo/uniseg (Unicode 15.0.0) where Rust uses unicode-segmentation 1.13.3 (Unicode 17.0.0); they differ for Indic conjuncts (rule GB9c), which Go counts as more than one cluster, so such a quick symbol that Rust keeps is dropped here. core/clipboard/history/graphemes_test.go records the cases.

// NineKeySidebarMaxSymbols is NINE_KEY_SIDEBAR_MAX_SYMBOLS (preferences.rs:3206-3207), Android NineKeySidebarPolicy.MAX_SYMBOLS.
const NineKeySidebarMaxSymbols = 30

// NineKeySidebarMaxSymbolCodePoints is NINE_KEY_SIDEBAR_MAX_SYMBOL_CODE_POINTS (preferences.rs:3208-3209), the most code points of one item.
const NineKeySidebarMaxSymbolCodePoints = 4

// NineKeySidebarMaxTextUTF16 is NINE_KEY_SIDEBAR_MAX_TEXT_UTF16 (preferences.rs:3210-3211): the most UTF-16 units of the space-joined form.
const NineKeySidebarMaxTextUTF16 = 200

// preferencesMaxQuickSymbols is the twelve items normalize_touch_quick_symbols keeps.
const preferencesMaxQuickSymbols = 12

// DefaultTouchQuickSymbols is default_touch_quick_symbols (preferences.rs:3176-3181); the slice is new on every call.
func DefaultTouchQuickSymbols() []string {
	return []string{"，", "。", "？", "！", "、", "；", "："}
}

// preferencesBadSymbolRune is char::is_whitespace or char::is_control: the Unicode White_Space property (unicode.IsSpace) or general category Cc (unicode.IsControl).
func preferencesBadSymbolRune(r rune) bool {
	return unicode.IsSpace(r) || unicode.IsControl(r)
}

// NormalizeTouchQuickSymbols is normalize_touch_quick_symbols (preferences.rs:3183-3204): each item trimmed; items that are not one grapheme cluster, hold whitespace or a control character, or repeat an earlier item are dropped; at most twelve are kept, and an empty result is DefaultTouchQuickSymbols.
func NormalizeTouchQuickSymbols(symbols []string) []string {
	normalized := []string{}
	for _, symbol := range symbols {
		value := strings.TrimSpace(symbol)
		if uniseg.GraphemeClusterCount(value) != 1 || strings.ContainsFunc(value, preferencesBadSymbolRune) || slices.Contains(normalized, value) {
			continue
		}
		normalized = append(normalized, value)
		if len(normalized) == preferencesMaxQuickSymbols {
			break
		}
	}
	if len(normalized) == 0 {
		return DefaultTouchQuickSymbols()
	}
	return normalized
}

// NormalizeNineKeySidebarSymbols is normalize_nine_key_sidebar_symbols (preferences.rs:3213-3239): each item trimmed; empty items, items of more than NineKeySidebarMaxSymbolCodePoints code points, items holding whitespace or a control character and repeats are dropped; the list ends before the item that would make it NineKeySidebarMaxSymbols + 1 long or its space-joined form longer than NineKeySidebarMaxTextUTF16 UTF-16 units. An empty result means the host's factory table. The result is never nil.
func NormalizeNineKeySidebarSymbols(symbols []string) []string {
	normalized := []string{}
	textUnits := 0
	for _, symbol := range symbols {
		value := strings.TrimSpace(symbol)
		if value == "" || utf8.RuneCountInString(value) > NineKeySidebarMaxSymbolCodePoints || strings.ContainsFunc(value, preferencesBadSymbolRune) || slices.Contains(normalized, value) {
			continue
		}
		// The first item has no separating space before it.
		units := preferencesUTF16Len(value)
		if len(normalized) > 0 {
			units++
		}
		if len(normalized) == NineKeySidebarMaxSymbols || textUnits+units > NineKeySidebarMaxTextUTF16 {
			break
		}
		textUnits += units
		normalized = append(normalized, value)
	}
	return normalized
}

// preferencesUTF16Len is str::encode_utf16().count().
func preferencesUTF16Len(value string) int {
	n := 0
	for _, r := range value {
		n += utf16.RuneLen(r)
	}
	return n
}

// ParseNineKeySidebarSymbols is parse_nine_key_sidebar_symbols (preferences.rs:3241-3245): split at any whitespace (str::split_whitespace, full-width spaces included), then NormalizeNineKeySidebarSymbols.
func ParseNineKeySidebarSymbols(text string) []string {
	return NormalizeNineKeySidebarSymbols(strings.Fields(text))
}

// FormatNineKeySidebarSymbols is format_nine_key_sidebar_symbols (preferences.rs:3247-3250), the items joined with one space.
func FormatNineKeySidebarSymbols(symbols []string) string {
	return strings.Join(symbols, " ")
}
