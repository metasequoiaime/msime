package vocabulary

import (
	"strings"
	"testing"
)

// Ported from crates/client-services/src/vocabulary/read_aloud.rs tests.

func vocabularyExpectReadAloud(t *testing.T, candidate, gloss, want string) {
	t.Helper()
	got, ok := ReadAloudText(candidate, gloss)
	if !ok || got != want {
		t.Fatalf("ReadAloudText(%q, %q) = %q, %v; want %q", candidate, gloss, got, ok, want)
	}
}

func vocabularyExpectNoReadAloud(t *testing.T, candidate, gloss string) {
	t.Helper()
	if got, ok := ReadAloudText(candidate, gloss); ok {
		t.Fatalf("ReadAloudText(%q, %q) = %q; want nothing to read", candidate, gloss, got)
	}
}

func TestVocabularyTheFirstSenseOfAnEnglishGlossIsRead(t *testing.T) {
	vocabularyExpectReadAloud(t, "面试", "interview; audition", "interview")
	vocabularyExpectReadAloud(t, "面试", "  job interview ；面谈", "job interview")
	vocabularyExpectReadAloud(t, "不", "don't", "don't")
	vocabularyExpectReadAloud(t, "等等", "etc.", "etc.")
	vocabularyExpectReadAloud(t, "电邮", "e-mail", "e-mail")
}

func TestVocabularyALaterLineIsUsedWhenTheFirstIsNotEnglish(t *testing.T) {
	vocabularyExpectReadAloud(t, "面试", "面接\u2028interview", "interview")
	vocabularyExpectReadAloud(t, "面试", "\n面接\ninterview\n", "interview")
	vocabularyExpectReadAloud(t, "面试", "面接\r\ninterview", "interview")
}

func TestVocabularySensesWithOtherScriptsDigitsOrBracketsAreNotRead(t *testing.T) {
	vocabularyExpectNoReadAloud(t, "面试", "面接")
	vocabularyExpectNoReadAloud(t, "面试", "interview (n.)")
	vocabularyExpectNoReadAloud(t, "一", "1")
	vocabularyExpectNoReadAloud(t, "面试", "-interview")
	vocabularyExpectNoReadAloud(t, "咖啡", "café")
	vocabularyExpectNoReadAloud(t, "面试", "")
	vocabularyExpectNoReadAloud(t, "", "")
}

func TestVocabularyAnEnglishCandidateIsReadWhenNoGlossIs(t *testing.T) {
	vocabularyExpectReadAloud(t, "hello", "", "hello")
	vocabularyExpectReadAloud(t, "hello", "你好", "hello")
	vocabularyExpectReadAloud(t, "你好", "hello", "hello")
}

func TestVocabularyTextLongerThanAHeadwordIsNotRead(t *testing.T) {
	if got, ok := EnglishText(strings.Repeat("a", MaxReadAloudChars+1)); ok {
		t.Fatalf("EnglishText of %d letters = %q; want nothing", MaxReadAloudChars+1, got)
	}
	if got, ok := EnglishText(strings.Repeat("a", MaxReadAloudChars)); !ok || len(got) != MaxReadAloudChars {
		t.Fatalf("EnglishText of %d letters = %q, %v", MaxReadAloudChars, got, ok)
	}
	// 整句的 AI 译文超过上限时不读，免得一点就念上一大段。
	vocabularyExpectNoReadAloud(t, "长句", strings.Repeat("word ", 20))
}

func TestVocabularyEnglishTextTrimsUnicodeWhitespace(t *testing.T) {
	// Rust's str::trim trims every White_Space character, including the ideographic space and NBSP.
	if got, ok := EnglishText("\u3000\u00a0hello  "); !ok || got != "hello" {
		t.Fatalf("EnglishText = %q, %v; want hello", got, ok)
	}
	// U+FEFF is not White_Space, so it stays and the text is not English.
	if got, ok := EnglishText("\ufeffhello"); ok {
		t.Fatalf("EnglishText with a BOM = %q; want nothing", got)
	}
}
