package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestAITranslationHTTPRequestKeepsDocumentErrors(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	aiTranslationHTTPRequestRegister(c, &Deps{})
	for _, input := range [][]byte{nil, []byte(`{"config":{},"input":{}}`)} {
		got, err := c.Call(context.Background(), "ai_translation_http_request", input)
		if err != nil || string(got) == "" {
			t.Fatalf("input %q = %s, err=%v", input, got, err)
		}
	}
	if got, err := c.Call(context.Background(), "ai_translation_http_request", []byte(`{"config":{"enabled":false},"input":{"text":"合成文本","source_language":"zh","target_language":"en"}}`)); err != nil || string(got) != `{"ok":true,"value":null}` {
		t.Fatalf("disabled = %s, err=%v", got, err)
	}
}
