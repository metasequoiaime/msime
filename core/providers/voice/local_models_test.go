package voice

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListLocalModelsMatchesCatalogAndInstalledMarker(t *testing.T) {
	root := t.TempDir()
	models, valid := ListLocalModels(root)
	if !valid || len(models) != 4 {
		t.Fatalf("valid=%v models=%d", valid, len(models))
	}
	if LocalModelDefaultID() != "x-asr-zh-en-streaming" {
		t.Fatalf("default = %q", LocalModelDefaultID())
	}
	if models[0].Memory != 500_000_000 || len(models[0].ImportFiles) != 1 || models[1].Memory != 600_000_000 || len(models[1].ImportFiles) != 2 {
		t.Fatalf("catalog projection = %#v", models[:2])
	}
	modelPath := filepath.Join(root, models[0].ID)
	if err := os.Mkdir(modelPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modelPath, "msime-model.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	models, valid = ListLocalModels(root)
	if !valid || !models[0].Installed || models[1].Installed {
		t.Fatalf("installed states = %v, %v", models[0].Installed, models[1].Installed)
	}
}

func TestListLocalModelsRejectsSymlinkedRootForInstallationState(t *testing.T) {
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "models")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	models, valid := ListLocalModels(link)
	if valid || len(models) != 4 || models[0].Installed {
		t.Fatalf("symlink root state = valid %v models %#v", valid, models)
	}
}
