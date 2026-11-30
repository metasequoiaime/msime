package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

func TestHandwritingProviderRejectsInvalidQueryBeforeSocket(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	handwritingProviderRegister(c, nil)
	params, err := json.Marshal(map[string]any{
		"query":       json.RawMessage(`{"language":"zh-CN","strokes":[]}`),
		"socket_path": "/missing/provider.sock",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "handwriting_provider_request", params)
	if err != nil || string(raw) != `{"error":"invalid handwriting query document","ok":false}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}
