package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

func TestCloudClipboardProviderRejectsInvalidRequestBeforeSocket(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudClipboardProviderRegister(c, nil)
	params, err := json.Marshal(map[string]any{
		"request":     json.RawMessage(`{"operation":"add","text":"bad\u0000text"}`),
		"socket_path": "/missing/provider.sock",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "cloud_clipboard_provider_request", params)
	if err != nil || string(raw) != `{"error":"invalid cloud clipboard request","ok":false}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}
