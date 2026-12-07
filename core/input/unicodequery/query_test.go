// SPDX-License-Identifier: GPL-3.0-only

package unicodequery

import "testing"

func TestQueryScalarValues(t *testing.T) {
	for code, want := range map[string]struct {
		text   string
		name   string
		weight int
	}{
		"4e00":   {"一", "U+4E00", 4},
		"1F600":  {"😀", "U+1F600", 5},
		"+41":    {"A", "U+0041", 2},
		"0":      {"\x00", "U+0000", 1},
		"00004e": {"N", "U+004E", 6},
		"10ffff": {string(rune(0x10ffff)), "U+10FFFF", 6},
	} {
		got, ok := Query(code)
		if !ok || got.Text != want.text || got.Pinyin != want.name || got.Weight != want.weight || got.Source != 8 {
			t.Errorf("Query(%q) = %#v, %v", code, got, ok)
		}
	}
}

func TestQueryRejectsInvalidScalars(t *testing.T) {
	for _, code := range []string{"", "+", "++41", "d800", "DFFF", "110000", "0000001", "4e0g", "-41", " 41", "４１"} {
		if _, ok := Query(code); ok {
			t.Errorf("Query(%q) accepted invalid code", code)
		}
	}
}
