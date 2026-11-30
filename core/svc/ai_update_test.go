package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestAIProviderUpdateReturnsGoPatch(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	aiUpdateRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "ai_provider_update", []byte(`{"provider":"openai","current":{"enabled":true,"provider":"deepseek","endpoint":"","model":""}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"enabled":true,"provider":"openai","endpoint":"https://api.openai.com/v1/chat/completions","model":"gpt-4.1-mini","endpoints":{},"models":{}}}` {
		t.Fatalf("got %s, err=%v", raw, err)
	}
}
