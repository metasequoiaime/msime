package svc

import (
	"context"
	"strings"
	"testing"

	"msime/core/wire"
)

func TestAiSkinJobWithoutNetworkValidatesInGo(t *testing.T) {
	fallback := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	aiSkinJobRegister(c, &Deps{Rust: fallback})
	for _, action := range []string{
		`{"operation":"create","prompt":"synthetic"}`,
		`{"operation":"get","id":"bad"}`,
		`{"operation":"delete","id":"bad"}`,
	} {
		raw, err := c.Call(context.Background(), "ai_skin_job", []byte(`{"directory":"/synthetic","action":`+action+`}`))
		if err != nil || string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called("ai_skin_job") {
			t.Fatalf("action=%s response=%s err=%v rust=%v", action, raw, err, fallback.called("ai_skin_job"))
		}
	}
}

func TestAiSkinJobKeepsSessionStoreOnRust(t *testing.T) {
	fallback := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	aiSkinJobRegister(c, &Deps{Rust: fallback})
	raw, err := c.Call(context.Background(), "ai_skin_job", []byte(`{"session_store":7,"action":{"operation":"get","id":"`+strings.Repeat("a", 48)+`"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"from":"rust"}}` || !fallback.called("ai_skin_job") {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called("ai_skin_job"))
	}
}
