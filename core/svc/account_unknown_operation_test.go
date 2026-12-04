package svc

import (
	"context"
	"testing"
)

func TestAccountUnknownOperationDoesNotUseRust(t *testing.T) {
	for _, request := range []string{
		`{"directory":"/synthetic","action":{"operation":"synthetic_unknown"}}`,
		`{"session_store":7,"action":{"operation":"synthetic_unknown"}}`,
	} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(request)}, &Deps{Rust: fallback})
		if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
			t.Fatalf("request=%s response=%s rust=%v", request, raw, fallback.called)
		}
	}
}

func TestAccountInvalidPurposeDoesNotUseRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"/synthetic","action":{"operation":"login","purpose":"synthetic"}}`),
	}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s rust=%v", raw, fallback.called)
	}
}

func TestAccountSessionAdoptUsesGo(t *testing.T) {
	fallback := &accountRustRecorder{}
	directory := t.TempDir()
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"session_adopt","item":"account","from":"settings"}}`),
	}, &Deps{Rust: fallback})
	if string(raw) != `{"ok":true,"value":{"outcome":"unchanged"}}` || fallback.called {
		t.Fatalf("response=%s rust=%v", raw, fallback.called)
	}
}
