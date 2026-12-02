package resources

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestVoiceRuntimeArchiveReportsMissingArchiveBeforeRust(t *testing.T) {
	archive, _, ok := voiceRuntimeArchive()
	if !ok || archive.Name == "" {
		t.Fatal("voice runtime archive lock missing")
	}
	state := t.TempDir()
	_, err := ImportResourcePackArchive(context.Background(), state, "voice-runtime", []string{filepath.Join(t.TempDir(), archive.Name)}, nil)
	if err == nil || !strings.Contains(err.Error(), "local_model_import_missing") {
		t.Fatalf("error=%v", err)
	}
}
