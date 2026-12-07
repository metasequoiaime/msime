// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "testing"

func TestAllHanMatchesEngineRanges(t *testing.T) {
	for _, test := range []struct {
		text string
		want bool
	}{
		{"你好", true},
		{"𠀀", true},
		{"hello", false},
		{"你a", false},
		{"", false},
	} {
		if got := allHan(test.text); got != test.want {
			t.Errorf("allHan(%q) = %v, want %v", test.text, got, test.want)
		}
	}
}
