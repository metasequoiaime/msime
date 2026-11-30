package translation

import "testing"

func TestCustomTranslationPlanFiltersAndDeduplicatesCandidates(t *testing.T) {
	got, ok := CustomTranslationPlan("ja", []TranslationPlanCandidate{
		{Text: "Hello", Source: 0}, {Text: "HELLO", Source: 0}, {Text: "你好", Source: 8},
		{Text: "😀", Source: 0}, {Text: "123", Source: 0}, {Text: "插件", Source: 7},
	})
	if !ok || len(got) != 3 {
		t.Fatalf("plan=%+v ok=%v", got, ok)
	}
	if got[0].Key != "hello" || got[1].Key != "hello" || got[2].TargetLanguage != "ja" {
		t.Fatalf("plan=%+v", got)
	}
	if _, ok := CustomTranslationPlan("zh", nil); ok {
		t.Fatal("Chinese target accepted")
	}
}

func TestTranslationPredicatesKeepMixedHanAndRejectEmoji(t *testing.T) {
	if !cloudTranslatableChinese("T恤") || !cloudTranslatableChinese("3D打印") {
		t.Fatal("mixed Han text rejected")
	}
	if cloudTranslatableChinese("你好😀") || cloudTranslatableEnglish("123") || !cloudTranslatableEnglish("hello-world") {
		t.Fatal("translation predicate mismatch")
	}
}
