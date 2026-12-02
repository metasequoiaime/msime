package svc

import (
	"context"
	"testing"
)

func TestDictionaryUnknownOperationDoesNotUseRust(t *testing.T) {
	fallback := &personalDictionaryRustRecorder{}
	raw := dictionaryAction(context.Background(), &Deps{Rust: fallback}, []byte(`{"options":{"api_version":1,"resources":"/resources","user_data":"/user","cache":"/cache","dictionaries":"/dictionaries","preferences":{}},"action":{"operation":"synthetic_unknown"}}`))
	if string(raw) != `{"error":"invalid dictionary request","ok":false}` || fallback.called {
		t.Fatalf("response=%s rust=%v", raw, fallback.called)
	}
}
