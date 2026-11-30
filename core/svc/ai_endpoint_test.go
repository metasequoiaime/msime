package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestAIEndpointCheckReturnsGoContract(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	aiEndpointRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "ai_endpoint_check", []byte(`"https://API.example.test/v1/chat/completions"`))
	if err != nil || string(raw) != `{"ok":true,"value":{"hint":"","origin":"https://api.example.test:443","problem":null}}` {
		t.Fatalf("got %s, err=%v", raw, err)
	}
}
