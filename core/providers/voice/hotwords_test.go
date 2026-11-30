package voice

import "testing"

func TestVoiceHotwordCorrectRewritesHomophones(t *testing.T) {
	got := VoiceHotwordCorrect("我在名天科技上班", []Hotword{{Text: "明天科技", Pinyin: "ming tian ke ji"}})
	if got != "我在明天科技上班" {
		t.Fatalf("got %q", got)
	}
}

func TestVoiceHotwordCorrectFuzzyReadings(t *testing.T) {
	hotwords := []Hotword{{Text: "张三", Pinyin: "zhang san"}, {Text: "牛郎", Pinyin: "niu lang"}, {Text: "心声", Pinyin: "xin sheng"}}
	for _, test := range []struct{ input, want string }{{"找赞散来了", "找张三来了"}, {"刘郎织女", "牛郎织女"}, {"星神", "心声"}} {
		if got := VoiceHotwordCorrect(test.input, hotwords); got != test.want {
			t.Errorf("%q -> %q, want %q", test.input, got, test.want)
		}
	}
}

func TestVoiceHotwordCorrectLongestAndExact(t *testing.T) {
	if got := VoiceHotwordCorrect("名天科技", []Hotword{{Text: "天科", Pinyin: "tian ke"}, {Text: "明天科技", Pinyin: "ming tian ke ji"}}); got != "明天科技" {
		t.Fatalf("longest got %q", got)
	}
	if got := VoiceHotwordCorrect("名天和铭天", []Hotword{{Text: "明天", Pinyin: "ming tian"}, {Text: "名天", Pinyin: "ming tian"}}); got != "名天和明天" {
		t.Fatalf("exact got %q", got)
	}
}

func TestVoiceHotwordCorrectSkipsInvalidWords(t *testing.T) {
	if got := VoiceHotwordCorrect("名天", []Hotword{{Text: "明天", Pinyin: "not-a-syllable"}}); got != "名天" {
		t.Fatalf("got %q", got)
	}
	if got := VoiceHotwordCorrect("abc", []Hotword{{Text: "明天", Pinyin: "ming tian"}}); got != "abc" {
		t.Fatalf("got %q", got)
	}
}

func TestVoiceHotwordsFromEntriesDerivesMissingPinyin(t *testing.T) {
	got := VoiceHotwordsFromEntries([]Hotword{{Text: "北京", Pinyin: "not-a-syllable"}}, 1)
	if len(got) != 1 || got[0].Pinyin != "bei jing" {
		t.Fatalf("hotwords = %#v", got)
	}
}
