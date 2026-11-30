package history

import (
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

// historyGraphemeCases are the strings the ported tests count grapheme clusters of, plus the scripts and sequences where the Unicode versions could part, each with the count unicode-segmentation 1.13.3 (Unicode 17.0.0, extended clusters, the graphemes(true) the Rust code calls) gave for it on 2026-11-16 from a scratch crate on the macOS build machine.
//
// differs marks the cases where uniseg v0.4.7 (Unicode 15.0.0) counts more: the Indic conjunct rule GB9c of Unicode 15.1 joins consonant + virama + consonant in Devanagari, Bengali and Malayalam (and the other scripts with an InCB=Linker virama), and uniseg does not implement it. A mobile entry or a category name in those scripts therefore counts more clusters in Go than in Rust: Go refuses some names of 9 to 12 Rust clusters and some mobile texts near MaxMobileTextCharacters that Rust accepts, and Categories fails with ErrInvalidData on a catalog whose names Rust accepted but Go counts past MaxCategoryNameCharacters. When uniseg implements GB9c these cases fail and differs should be cleared.
var historyGraphemeCases = []struct {
	name    string
	text    string
	rust    int
	differs bool
}{
	{"mobile 4001 han", strings.Repeat("家", 4001), 4001, false},
	{"family at the byte limit", strings.Repeat("👩‍👩‍👧‍👦", MaxMobileTextBytes/len("👩‍👩‍👧‍👦")), 4000, false},
	{"family over the byte limit", strings.Repeat("👩‍👩‍👧‍👦", MaxMobileTextBytes/len("👩‍👩‍👧‍👦")+1), 4001, false},
	{"12 technologists", strings.Repeat("👩‍💻", 12), 12, false},
	{"13 technologists", strings.Repeat("👩‍💻", 13), 13, false},
	{"15 han", "十三个汉字十三个汉字十三个汉字", 15, false},
	{"category name", "合成分类", 4, false},
	{"padded category name", "  合成分类  ", 8, false},
	{"export text", "  合成😀\r\n" + strings.Repeat("家", 5000) + "\n尾行  ", 5011, false},
	{"whitespace", " \n\t", 3, false},
	{"emoji over the byte limit", strings.Repeat("😀", 25001), 25001, false},
	{"han over the character limit", strings.Repeat("家", 10001), 10001, false},
	{"multi-line", "line\nfeed\tvalue", 15, false},
	{"controls", "bell\u0007form\u000cdelete\u007fnext\u0085", 22, false},
	{"legacy", "synthetic legacy", 16, false},
	{"devanagari conjunct", "क्ष", 1, true},
	{"devanagari word", "क्षत्रिय", 3, true},
	{"combining acute", "é", 1, false},
	{"crlf", "\r\n", 1, false},
	{"two flags", "🇯🇵🇨🇳", 2, false},
	{"skin tone", "👍🏽", 1, false},
	{"thai sara am", "กำ", 1, false},
	{"hangul syllable", "각", 1, false},
	{"arabic prepend", "؀١", 1, false},
	{"kirat rai (unicode 16)", "\U00016D43\U00016D63", 2, false},
	{"zwj after a letter", "a‍", 1, false},
	{"kiss with skin tones", "👨🏻‍❤️‍💋‍👨🏼", 1, false},
	{"tamil virama", "ப்", 1, false},
	{"bengali conjunct", "ক্ষ", 1, true},
	{"malayalam conjunct", "ത്ര", 1, true},
}

func TestClipboardHistoryGraphemeCountsMatchUnicodeSegmentation(t *testing.T) {
	for _, c := range historyGraphemeCases {
		got := uniseg.GraphemeClusterCount(c.text)
		switch {
		case !c.differs && got != c.rust:
			t.Errorf("%s: uniseg counts %d, unicode-segmentation %d", c.name, got, c.rust)
		case c.differs && got <= c.rust:
			t.Errorf("%s: uniseg counts %d, unicode-segmentation %d; the recorded Unicode-version difference is gone, update differs and the package comment", c.name, got, c.rust)
		case c.differs:
			t.Logf("%s: uniseg counts %d, unicode-segmentation %d (Unicode 15.0 without GB9c)", c.name, got, c.rust)
		}
	}
}
