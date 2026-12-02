package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

func TestPluginsMentionsMalformedActionsDoNotFallBackToRust(t *testing.T) {
	for _, action := range []string{
		`{"operation":"load_mentions","extra":true}`,
		`{"operation":"save_mentions","entries":[],"extra":true}`,
	} {
		rust := &pluginsRemoveRustRecorder{}
		c := wire.New(wire.Options{})
		pluginsRegister(c, &Deps{Rust: rust})
		request, err := json.Marshal(map[string]any{
			"state_root": t.TempDir(),
			"action":     json.RawMessage(action),
		})
		if err != nil {
			t.Fatal(err)
		}
		raw, callErr := c.Call(context.Background(), "plugins", request)
		c.Close()
		if callErr != nil || string(raw) != `{"error":"invalid","ok":false}` || rust.called {
			t.Fatalf("action=%s response=%s err=%v rust=%v", action, raw, callErr, rust.called)
		}
	}
}
