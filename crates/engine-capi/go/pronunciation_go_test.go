// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "testing"

func TestPronunciationEnglishWordsMatchesEngineRules(t *testing.T) {
	for _, test := range []struct {
		text string
		want []string
	}{
		{"to love", []string{"love"}},
		{"a blue bird", []string{"blue", "bird"}},
		{"well-known", []string{"well-known"}},
		{"hello, greeting", []string{"hello"}},
		{"(broken", nil},
		{"123", nil},
	} {
		if got := pronunciationEnglishWords(test.text); !sameStrings(got, test.want) {
			t.Errorf("pronunciationEnglishWords(%q) = %#v, want %#v", test.text, got, test.want)
		}
	}
}

func TestPronunciationTargetTermNormalizesGlossText(t *testing.T) {
	for _, test := range []struct {
		text string
		want string
	}{
		{"Katze (f.)", "Katze"},
		{"猫；cat", "猫"},
		{"кот, кошка", "кот"},
		{"(broken", ""},
	} {
		if got := pronunciationTerm(test.text, "de"); got != test.want {
			t.Errorf("pronunciationTerm(%q) = %q, want %q", test.text, got, test.want)
		}
	}
}

func TestPronunciationLookupTermsAreSortedAndUnique(t *testing.T) {
	got := uniqueStrings([]string{"you", "hello", "you", "a"})
	want := []string{"a", "hello", "you"}
	if !sameStrings(got, want) {
		t.Fatalf("uniqueStrings = %#v, want %#v", got, want)
	}
}

func TestPronunciationItemReadingUsesAllEnglishWords(t *testing.T) {
	known := map[string]string{"blue": "bluː", "bird": "bɜːd"}
	if got := pronunciationItemReading(pronunciationItem{Text: "a blue bird", Language: "en"}, known); got != "/bluː bɜːd/" {
		t.Fatalf("reading = %q", got)
	}
	if got := pronunciationItemReading(pronunciationItem{Text: "a blue bird", Language: "en"}, map[string]string{"blue": "bluː"}); got != "" {
		t.Fatalf("partial reading = %q", got)
	}
}

func sameStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
