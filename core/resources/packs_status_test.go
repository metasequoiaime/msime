package resources

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestResourcePackStatusesRecognizePublishedAndOutdatedPacks(t *testing.T) {
	state := t.TempDir()
	packRoot := filepath.Join(state, "resource-packs", "japanese")
	if err := os.MkdirAll(packRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	set, ok := ResourcePackSet("japanese")
	if !ok {
		t.Fatal("japanese lock is unavailable")
	}
	for _, artifact := range set.Artifacts {
		if err := os.WriteFile(filepath.Join(packRoot, artifact.Name), []byte("synthetic"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	manifest := struct {
		Pack         string     `json:"pack"`
		SourceCommit string     `json:"source_commit"`
		Artifacts    []Artifact `json:"artifacts"`
	}{Pack: "japanese", SourceCommit: set.SourceCommit, Artifacts: set.Artifacts}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packRoot, "msime-model.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	statuses := ResourcePackStatuses(state)
	wantIDs := []string{"japanese", "language-dictionaries", "handwriting", "settled-model", "grammar-model-wanxiang", "grammar-model-baguwen", "grammar-model-baguwen-compact", "offline-glosses", "pronunciations", "target-pronunciations", "voice-runtime", "wubi", "ocr-module-android", "rerank-model-small", "local-translation"}
	if len(statuses) != len(wantIDs) || statuses[0].ID != "japanese" || statuses[0].State != PackInstalled {
		t.Fatalf("published status = %+v", statuses)
	}
	for index, want := range wantIDs {
		if statuses[index].ID != want {
			t.Fatalf("resource pack order = %+v", statuses)
		}
	}
	manifest.Artifacts[0].SHA256 = "0" + manifest.Artifacts[0].SHA256[1:]
	data, err = json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packRoot, "msime-model.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	statuses = ResourcePackStatuses(state)
	if statuses[0].State != PackOutdated {
		t.Fatalf("changed manifest status = %+v", statuses[0])
	}
}

func TestResourcePackStatusesRejectSymlinkedStateRoot(t *testing.T) {
	state := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(state, "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	statuses := ResourcePackStatuses(link)
	if len(statuses) == 0 || statuses[0].State != PackMissing {
		t.Fatalf("symlinked root status = %+v", statuses)
	}
}
