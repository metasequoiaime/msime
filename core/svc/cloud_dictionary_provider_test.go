package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

func TestCloudDictionaryProviderRejectsInvalidRequestBeforeSocket(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryProviderRegister(c, nil)
	params, err := json.Marshal(map[string]any{
		"request":     json.RawMessage(`{"operation":"unknown"}`),
		"socket_path": "/missing/provider.sock",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "cloud_dictionary_provider_request", params)
	if err != nil || string(raw) != `{"error":"invalid cloud dictionary request","ok":false}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}
