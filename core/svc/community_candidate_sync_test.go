package svc

import (
	"context"
	"testing"

	"msime/core/skin/editor"
)

type candidateSyncRustRecorder struct {
	called bool
}

func (r *candidateSyncRustRecorder) Call(context.Context, string, []byte) ([]byte, error) {
	r.called = true
	return []byte(`{"ok":true,"value":{"id":"synthetic"}}`), nil
}

func TestCandidateSyncDraftUsesGoForSupportedImages(t *testing.T) {
	rust := &candidateSyncRustRecorder{}
	draft := editor.Draft{
		ID:       "synthetic",
		Manifest: "schema_version = 1\nid = 'synthetic'\nname = 'Synthetic'\nversion = '1.0'\nbase = 'night'\npreview = 'assets/preview.png'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n",
		Files:    map[string]string{"assets/preview.png": candidateEditorPNG},
	}
	if err := candidateSyncDraft(context.Background(), rust, draft, "check", nil); err != nil {
		t.Fatalf("Go check failed: %v", err)
	}
	root := t.TempDir()
	if err := candidateSyncDraft(context.Background(), rust, draft, "create", &root); err != nil {
		t.Fatalf("Go install failed: %v", err)
	}
	if rust.called {
		t.Fatal("supported candidate skin draft reached Rust")
	}
}
