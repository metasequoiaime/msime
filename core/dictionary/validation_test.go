package dictionary

import (
	"errors"
	"testing"
)

func TestValidateNormalizesSupportedEntries(t *testing.T) {
	cases := []struct {
		name string
		in   Entry
		want Entry
	}{
		{"pinyin", Entry{Kind: "pinyin", Key: "NI HAO", Value: "你好", Weight: 10}, Entry{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 10}},
		{"wubi", Entry{Kind: "wubi", Key: "WQ", Value: "你", Weight: 10}, Entry{Kind: "wubi", Key: "wq", Value: "你", Weight: 10}},
		{"cantonese", Entry{Kind: "cantonese", Key: "NEI5'HOU2", Value: "你好", Weight: 10}, Entry{Kind: "cantonese", Key: "nei hou", Value: "你好", Weight: 10}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got, err := Validate(test.in)
			if err != nil || got != test.want {
				t.Fatalf("got=%+v err=%v want=%+v", got, err, test.want)
			}
		})
	}
}

func TestValidateRejectsEngineBoundaries(t *testing.T) {
	cases := []struct {
		name string
		in   Entry
		err  error
	}{
		{"incomplete pinyin", Entry{Kind: "pinyin", Key: "xyzzy", Value: "你好", Weight: 1}, ErrIncompletePinyin},
		{"pinyin count", Entry{Kind: "pinyin", Key: "ni", Value: "你好", Weight: 1}, ErrPinyinCount},
		{"wubi", Entry{Kind: "wubi", Key: "abcde", Value: "你", Weight: 1}, ErrInvalidWubiCode},
		{"quick", Entry{Kind: "quick_phrase", Key: "a-1", Value: "词", Weight: 1}, ErrInvalidQuickPhraseCode},
		{"english", Entry{Kind: "english", Key: "word_", Value: "词", Weight: 1}, ErrInvalidEnglishCode},
		{"cantonese", Entry{Kind: "cantonese", Key: "123", Value: "你", Weight: 1}, ErrInvalidCantoneseCode},
		{"weight", Entry{Kind: "english", Key: "word", Value: "词", Weight: 0}, ErrWeightOutOfRange},
		{"control", Entry{Kind: "english", Key: "word", Value: "词\x00", Weight: 1}, ErrControlCharacter},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := Validate(test.in)
			if !errors.Is(err, test.err) {
				t.Fatalf("err=%v want=%v", err, test.err)
			}
		})
	}
}
