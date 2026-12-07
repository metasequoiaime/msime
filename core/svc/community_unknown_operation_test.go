package svc

import (
	"context"
	"testing"
)

func TestCommunityUnknownOperationDoesNotFallBackToRust(t *testing.T) {
	fallback := &pluginsRemoveRustRecorder{}
	raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"directory":"/synthetic","action":{"operation":"synthetic_unknown"}}`)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"community_invalid","ok":false}` || fallback.called {
		t.Fatalf("unknown operation = %s, rust=%v", raw, fallback.called)
	}
}
