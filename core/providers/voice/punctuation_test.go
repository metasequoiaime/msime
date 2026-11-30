package voice

import (
	"slices"
	"testing"
)

// Ports of the 11 tests of crates/client-providers/src/voice/punctuation.rs.

func voicePunctuationAll(text string) []string {
	return []string{
		ApplyPunctuation(text, PunctuationOmitTrailing),
		ApplyPunctuation(text, PunctuationOmitAll),
		ApplyPunctuation(text, PunctuationSpace),
	}
}

func voicePunctuationExpect(t *testing.T, text string, mode PunctuationMode, want string) {
	t.Helper()
	if got := ApplyPunctuation(text, mode); got != want {
		t.Errorf("ApplyPunctuation(%q, %v) = %q, want %q", text, mode, got, want)
	}
}

func voicePunctuationExpectAll(t *testing.T, text string, want ...string) {
	t.Helper()
	if got := voicePunctuationAll(text); !slices.Equal(got, want) {
		t.Errorf("all(%q) = %q, want %q", text, got, want)
	}
}

func TestVoicePunctuationParseRoundTripsAndFallsBackToAuto(t *testing.T) {
	for _, mode := range []PunctuationMode{PunctuationAuto, PunctuationOmitTrailing, PunctuationOmitAll, PunctuationSpace} {
		if got := ParsePunctuationMode(mode.String()); got != mode {
			t.Errorf("ParsePunctuationMode(%q) = %v, want %v", mode.String(), got, mode)
		}
	}
	if got := ParsePunctuationMode(""); got != PunctuationAuto {
		t.Errorf("empty mode parsed as %v", got)
	}
	if got := ParsePunctuationMode("strip_quotes"); got != PunctuationAuto {
		t.Errorf("unknown mode parsed as %v", got)
	}
	// The Rust test reads Preferences::default().voice_input.punctuation_mode, which is "auto" (crates/client-core/src/preferences/tests.rs:2189); the Go preferences do not exist in this package, so the stored values are parsed directly.
	if got := ParsePunctuationMode("auto"); got != PunctuationAuto {
		t.Errorf("default preference parsed as %v", got)
	}
	if got := ParsePunctuationMode("omit_trailing"); got != PunctuationOmitTrailing {
		t.Errorf("omit_trailing parsed as %v", got)
	}
	if got := ParsePunctuationMode(" space\n"); got != PunctuationSpace {
		t.Errorf("padded mode parsed as %v", got)
	}
}

func TestVoicePunctuationAutoKeepsTheRecognizerOutput(t *testing.T) {
	voicePunctuationExpect(t, " 你好。 ", PunctuationAuto, " 你好。 ")
}

func TestVoicePunctuationIssueExamples(t *testing.T) {
	voicePunctuationExpect(t, "你好。", PunctuationOmitTrailing, "你好")
	voicePunctuationExpect(t, "明天去那里玩？", PunctuationOmitTrailing, "明天去那里玩")
	voicePunctuationExpectAll(t, "天啊！他是谁？", "天啊！他是谁", "天啊他是谁", "天啊 他是谁")
}

func TestVoicePunctuationTrailingRunsAndWhitespaceAreRemovedTogether(t *testing.T) {
	voicePunctuationExpect(t, "真的吗？！……", PunctuationOmitTrailing, "真的吗")
	voicePunctuationExpect(t, "Really?! ", PunctuationOmitTrailing, "Really")
	voicePunctuationExpect(t, "好的，我知道了。", PunctuationOmitTrailing, "好的，我知道了")
}

func TestVoicePunctuationQuotesAndBracketsAreKept(t *testing.T) {
	voicePunctuationExpectAll(t, "他说：“好的。”（笑）", "他说：“好的。”（笑）", "他说“好的”（笑）", "他说 “好的”（笑）")
}

func TestVoicePunctuationTrailingPunctuationInsideClosingMarksIsRemoved(t *testing.T) {
	voicePunctuationExpect(t, "他说：“明天见。”", PunctuationOmitTrailing, "他说：“明天见”")
	voicePunctuationExpect(t, "好吧（真的？）", PunctuationOmitTrailing, "好吧（真的）")
	voicePunctuationExpect(t, "他问「去哪？！」 ", PunctuationOmitTrailing, "他问「去哪」")
	voicePunctuationExpect(t, "他说：“好。”）", PunctuationOmitTrailing, "他说：“好”）")
	voicePunctuationExpect(t, "（。）", PunctuationOmitTrailing, "（）")
	voicePunctuationExpect(t, "”", PunctuationOmitTrailing, "”")
}

func TestVoicePunctuationNumbersAndAddressesKeepTheirDotsAndColons(t *testing.T) {
	voicePunctuationExpectAll(t, "涨了3.5%，10:30和10：30见，共1,000元。",
		"涨了3.5%，10:30和10：30见，共1,000元",
		"涨了3.5%10:30和10：30见共1,000元",
		"涨了3.5% 10:30和10：30见 共1,000元",
	)
	voicePunctuationExpect(t, "打开 example.com 看 v1.2.", PunctuationOmitAll, "打开 example.com 看 v1.2")
}

func TestVoicePunctuationLatinWordsStayApart(t *testing.T) {
	voicePunctuationExpect(t, "Hello, world.", PunctuationOmitAll, "Hello world")
	voicePunctuationExpect(t, "Hello,world", PunctuationOmitAll, "Hello world")
	voicePunctuationExpect(t, "Hello , world", PunctuationSpace, "Hello world")
	voicePunctuationExpect(t, "你好，世界", PunctuationOmitAll, "你好世界")
	voicePunctuationExpect(t, "我用iPhone，很好用", PunctuationOmitAll, "我用iPhone很好用")
}

func TestVoicePunctuationLeadingPunctuationLeavesNoSpace(t *testing.T) {
	voicePunctuationExpect(t, "，好的", PunctuationSpace, "好的")
	voicePunctuationExpect(t, "…好的", PunctuationOmitAll, "好的")
}

func TestVoicePunctuationPunctuationOnlyBecomesEmpty(t *testing.T) {
	voicePunctuationExpectAll(t, "。", "", "", "")
	voicePunctuationExpectAll(t, " ？！ ", "", "", "")
}

func TestVoicePunctuationOtherSymbolsAreUntouched(t *testing.T) {
	voicePunctuationExpect(t, "don't 用 user@mail 和 co-op~", PunctuationOmitAll, "don't 用 user@mail 和 co-op~")
}
