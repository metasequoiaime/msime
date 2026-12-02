package svc

import (
	"context"
	"testing"
)

func TestCloudSyncUnknownOperationDoesNotFallBackToRust(t *testing.T) {
	fallback := &cloudSyncRustRecorder{}
	raw := cloudSync(&Request{Ctx: context.Background(), Method: "cloud_sync", Params: []byte(`{"state_directory":"/synthetic","action":{"operation":"synthetic_unknown"}}`)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"cloud_sync_invalid","ok":false}` || fallback.called {
		t.Fatalf("unknown operation = %s, rust=%v", raw, fallback.called)
	}
}
