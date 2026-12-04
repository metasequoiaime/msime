package svc

import (
	"testing"

	"msime/core/skin/editor"
)

func TestCandidateSyncDraftUsesGoForSupportedImages(t *testing.T) {
	draft := editor.Draft{
		ID:       "synthetic",
		Manifest: "schema_version = 1\nid = 'synthetic'\nname = 'Synthetic'\nversion = '1.0'\nbase = 'night'\npreview = 'assets/preview.png'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n",
		Files:    map[string]string{"assets/preview.png": candidateEditorPNG},
	}
	if err := candidateSyncDraft(draft, "check", nil); err != nil {
		t.Fatalf("Go check failed: %v", err)
	}
	root := t.TempDir()
	if err := candidateSyncDraft(draft, "create", &root); err != nil {
		t.Fatalf("Go install failed: %v", err)
	}
}
