package svc

import (
	"context"
	"testing"
)

func TestCommunityMissingOperationDoesNotFallBackToRust(t *testing.T) {
	fallback := &pluginsRemoveRustRecorder{}
	raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"directory":"/synthetic","action":{}}`)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"community_invalid","ok":false}` || fallback.called {
		t.Fatalf("missing operation = %s, rust=%v", raw, fallback.called)
	}
}
