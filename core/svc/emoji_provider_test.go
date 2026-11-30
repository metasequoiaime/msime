package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

func TestEmojiProviderRejectsInvalidQueryBeforeSocket(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	emojiProviderRegister(c, nil)
	params, err := json.Marshal(map[string]any{
		"query":       json.RawMessage(`{"search":"bad\u0000"}`),
		"socket_path": "/missing/provider.sock",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "emoji_provider_request", params)
	if err != nil || string(raw) != `{"error":"invalid emoji query document","ok":false}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}
