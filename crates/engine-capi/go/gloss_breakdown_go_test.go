// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "testing"

func TestGlossBreakdownGoPiecesKeepFirstOccurrence(t *testing.T) {
	got := glossPiecesToAsk([]string{"我喜欢你", "喜欢"})
	want := []string{"我", "我喜", "我喜欢", "我喜欢你", "喜", "喜欢", "喜欢你", "欢", "欢你", "你"}
	if len(got) != len(want) {
		t.Fatalf("pieces = %#v, want %#v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("pieces[%d] = %q, want %q", index, got[index], want[index])
		}
	}
}

func TestGlossBreakdownGoRenderUsesLongestKnownPiece(t *testing.T) {
	known := map[string]string{
		"我":  "I",
		"喜欢": "like; enjoy",
		"你":  "you",
	}
	if got := renderGloss("我喜欢你", known); got != "我 I · 喜欢 like · 你 you" {
		t.Fatalf("render = %q", got)
	}
	if got := renderGloss("我喜欢", map[string]string{"我": "I"}); got != "" {
		t.Fatalf("one gloss should be omitted, got %q", got)
	}
}

func TestGlossBreakdownGoEligibilityMatchesEngineRanges(t *testing.T) {
	for _, test := range []struct {
		text string
		want bool
	}{
		{"我喜欢", true},
		{"𠀀你", true},
		{"我", false},
		{"我a", false},
		{"我\n你", false},
	} {
		if got := eligibleGlossText(test.text); got != test.want {
			t.Errorf("eligibleGlossText(%q) = %v, want %v", test.text, got, test.want)
		}
	}
}
