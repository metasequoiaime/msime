package svc

import (
	"context"
	"testing"
)

func TestAccountPreferencesPutWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"preferences_put","revision":7,"document":{"input.enabled":true}}}`),
	}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountPreferencesPutWithoutNetworkStillRejectsInvalidAction(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"preferences_put","revision":7,"document":{},"extra":true}}`),
	}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}
