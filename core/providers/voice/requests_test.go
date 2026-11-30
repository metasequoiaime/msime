package voice

import (
	"errors"
	"strings"
	"testing"
)

// The transform and bound parts of crates/host-api/src/tests.rs voice_number_normalization_follows_the_model_kind and voice_punctuation_follows_the_mode_and_rejects_malformed_requests; the JSON decoding, missing-field and null-pointer cases belong to the layer that decodes the request.

func TestVoiceRequestsNumberNormalizationFollowsTheModelKind(t *testing.T) {
	for _, tc := range []struct{ text, kind, want string }{
		{"二零零二年收窄了百分之五十七，一夜之间", "offline_transducer", "2002年收窄了57%，一夜之间"},
		{"下午三点十分出发", "online_transducer", "下午3点10分出发"},
		// 自带 ITN 的模型不再改写，汉字留给它自己决定。
		{"二零零二年", "offline_sense_voice", "二零零二年"},
	} {
		got, err := NormalizeNumbersRequest(tc.text, tc.kind)
		if err != nil || got != tc.want {
			t.Errorf("NormalizeNumbersRequest(%q, %q) = %q, %v; want %q", tc.text, tc.kind, got, err, tc.want)
		}
	}
	if _, err := NormalizeNumbersRequest(strings.Repeat("一", 10_000), "offline_transducer"); err != nil {
		t.Errorf("text at the bound rejected: %v", err)
	}
	for _, tc := range []struct{ name, text, kind string }{
		{"too long", strings.Repeat("一", 10_001), "offline_transducer"},
		{"nul in text", "一\x00二", "offline_transducer"},
		{"invalid UTF-8", "一\xff", "offline_transducer"},
		{"kind over 64 bytes", "一", strings.Repeat("k", 65)},
		{"control in kind", "一", "offline\ntransducer"},
	} {
		if _, err := NormalizeNumbersRequest(tc.text, tc.kind); !errors.Is(err, ErrInvalidNumbersRequest) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, ErrInvalidNumbersRequest)
		}
	}
}

func TestVoiceRequestsPunctuationFollowsTheModeAndRejectsMalformedRequests(t *testing.T) {
	for _, tc := range []struct{ mode, want string }{
		{"auto", "天啊！他是谁？"},
		{"omit_trailing", "天啊！他是谁"},
		{"omit_all", "天啊他是谁"},
		{"space", "天啊 他是谁"},
		// 不认识的方式不改动识别结果。
		{"from_a_newer_version", "天啊！他是谁？"},
	} {
		got, err := PunctuationRequest("天啊！他是谁？", tc.mode)
		if err != nil || got != tc.want {
			t.Errorf("PunctuationRequest(mode %q) = %q, %v; want %q", tc.mode, got, err, tc.want)
		}
	}
	if got, err := PunctuationRequest("。", "omit_trailing"); err != nil || got != "" {
		t.Errorf("punctuation only = %q, %v; want empty", got, err)
	}
	// A line break is accepted in the transcript (only NUL is refused) and, being whitespace next to a removed run, becomes one space.
	if got, err := PunctuationRequest("好。\n好", "omit_all"); err != nil || got != "好 好" {
		t.Errorf("multi-line text = %q, %v", got, err)
	}
	for _, tc := range []struct{ name, text, mode string }{
		{"too long", strings.Repeat("好", 10_001), "omit_all"},
		{"nul in text", "好\x00", "omit_all"},
		{"invalid UTF-8", "好\xff", "omit_all"},
		{"mode over 64 bytes", "好", strings.Repeat("m", 65)},
		{"control in mode", "好", "omit_all\t"},
	} {
		if _, err := PunctuationRequest(tc.text, tc.mode); !errors.Is(err, ErrInvalidPunctuationRequest) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, ErrInvalidPunctuationRequest)
		}
	}
}
