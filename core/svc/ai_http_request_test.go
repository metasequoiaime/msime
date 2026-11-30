package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestAIHTTPRequestKeepsBufferAndDocumentErrors(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	aiHTTPRequestRegister(c, &Deps{})
	for _, input := range [][]byte{nil, []byte(`{"unknown":true}`)} {
		got, err := c.Call(context.Background(), "ai_http_request", input)
		if err != nil || string(got) == "" {
			t.Fatalf("input %q = %s, err=%v", input, got, err)
		}
	}
	if got, err := c.Call(context.Background(), "ai_http_request", []byte(`{"config":{"enabled":false},"input":{"segmented_pinyin":["ni"],"context":"","candidate_limit":3}}`)); err != nil || string(got) != `{"ok":true,"value":null}` {
		t.Fatalf("disabled = %s, err=%v", got, err)
	}
}
