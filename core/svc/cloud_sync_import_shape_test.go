package svc

import (
	"context"
	"testing"
)

func TestCloudSyncImportLegacyInvalidShapesDoNotFallBackToRust(t *testing.T) {
	fallback := &cloudSyncRustRecorder{}
	for _, action := range []string{
		`{"operation":"import_legacy"}`,
		`{"operation":"import_legacy","ios_v1":[]}`,
		`{"operation":"import_legacy","android":[]}`,
		`{"operation":"import_legacy","ios_v1":{},"android":{}}`,
	} {
		raw := cloudSync(&Request{Ctx: context.Background(), Method: "cloud_sync", Params: []byte(`{"state_directory":"/synthetic","action":` + action + `}`)}, &Deps{Rust: fallback})
		if string(raw) != `{"error":"cloud_sync_invalid","ok":false}` || fallback.called {
			t.Fatalf("action=%s response=%s rust=%v", action, raw, fallback.called)
		}
	}
}
