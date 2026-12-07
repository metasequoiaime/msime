package svc

import (
	"context"
	"testing"
)

type communityEngineFake struct {
	answer []byte
	calls  int
}

func (f *communityEngineFake) Community([]byte) ([]byte, error) {
	f.calls++
	return f.answer, nil
}

func TestCommunityNativeFallbackUsesEngine(t *testing.T) {
	fake := &communityEngineFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	request := &Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"candidate_skin_list"}}`)}
	answer := communityRustBoundary(request, &Deps{CommunityEngine: fake})
	if string(answer) != string(fake.answer) || fake.calls != 1 {
		t.Fatalf("answer=%s calls=%d", answer, fake.calls)
	}
}

func TestCommunityUnknownOperationDoesNotFallBackToRust(t *testing.T) {
	fallback := &pluginsRemoveRustRecorder{}
	raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"directory":"/synthetic","action":{"operation":"synthetic_unknown"}}`)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"community_invalid","ok":false}` || fallback.called {
		t.Fatalf("unknown operation = %s, rust=%v", raw, fallback.called)
	}
}

func TestCommunityMissingEngineDoesNotFallBackToRust(t *testing.T) {
	fallback := &pluginsRemoveRustRecorder{}
	request := &Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"candidate_skin_list"}}`)}
	answer := communityRustBoundary(request, &Deps{Rust: fallback})
	if string(answer) != `{"error":"engine_unavailable","ok":false}` || fallback.called {
		t.Fatalf("answer=%s, rust=%v", answer, fallback.called)
	}
}
