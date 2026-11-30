package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestTranslationParseTencentResponseMatchesExportSemantics(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	translationRegister(c, &Deps{})
	got, err := c.Call(context.Background(), "parse_tencent_translation_response", []byte(`{"body":"{\"Response\":{\"TargetTextList\":[\" hello \",\"\"]}}","expected":2}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"ok":true,"value":["hello",null]}` {
		t.Fatalf("got %s", got)
	}
}

func TestTranslationParseTencentResponseRejectsBounds(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	translationRegister(c, &Deps{})
	got, err := c.Call(context.Background(), "parse_tencent_translation_response", []byte(`{"body":"x","expected":0}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"error":"invalid Tencent response buffer","ok":false}` {
		t.Fatalf("got %s", got)
	}
}

func TestTranslationResponseMethodsMatchRustEnvelopes(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	translationRegister(c, &Deps{})
	cases := []struct {
		method string
		params string
		want   string
	}{
		{"format_translation_gloss", `"test\nfoo "`, `{"ok":true,"value":"test foo"}`},
		{"parse_ai_translation_response", `"{\"choices\":[{\"message\":{\"content\":\"{\\\"translation\\\":\\\"synthetic\\\"}\"}}]}"`, `{"ok":true,"value":"synthetic"}`},
		{"parse_custom_translation_response", `"{\"data\":{\"text\":\"\",\"translation\":\"synthetic\"}}"`, `{"ok":true,"value":"synthetic"}`},
		{"parse_niutrans_translation_response", `"{\"tgtText\":\" synthetic\\ngloss \"}"`, `{"ok":true,"value":"synthetic gloss"}`},
	}
	for _, tc := range cases {
		raw, err := c.Call(context.Background(), tc.method, []byte(tc.params))
		if err != nil {
			t.Fatal(tc.method, err)
		}
		if string(raw) != tc.want {
			t.Errorf("%s = %s, want %s", tc.method, raw, tc.want)
		}
	}
}
