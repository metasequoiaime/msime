package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

func TestVoiceProviderRejectsInvalidQueryBeforeSocket(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	voiceProviderRegister(c, nil)
	params, err := json.Marshal(map[string]any{
		"query":       json.RawMessage(`{"language":"zh-CN","generation":0}`),
		"socket_path": "/missing/provider.sock",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "voice_provider_request", params)
	if err != nil || string(raw) != `{"error":"invalid voice query document","ok":false}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}
