package resources

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestAdoptResourcePackMovesAndPublishesVerifiedFiles(t *testing.T) {
	previous := resourcePackSets
	t.Cleanup(func() { resourcePackSets = previous })
	bytes := []byte("synthetic resource bytes")
	digest := sha256.Sum256(bytes)
	resourcePackSets = func() map[string]ResourceSet {
		return map[string]ResourceSet{"synthetic": {SourceCommit: "0123456789012345678901234567890123456789", Artifacts: []Artifact{{Name: "model.bin", URL: "https://example.invalid/model.bin", SHA256: hex.EncodeToString(digest[:]), Size: uint64(len(bytes))}}}}
	}
	state := t.TempDir()
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "model.bin"), bytes, 0o600); err != nil {
		t.Fatal(err)
	}
	path, err := AdoptResourcePack(state, "synthetic", source)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(state, "resource-packs", "synthetic") {
		t.Fatalf("path = %q", path)
	}
	if _, err := os.Stat(filepath.Join(source, "model.bin")); !os.IsNotExist(err) {
		t.Fatalf("source file remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(path, "model.bin")); err != nil {
		t.Fatal(err)
	}
	if _, err := AdoptResourcePack(state, "synthetic", source); err != nil {
		t.Fatalf("already installed = %v", err)
	}
}

func TestAdoptResourcePackRestoresFilesAfterIntegrityFailure(t *testing.T) {
	previous := resourcePackSets
	t.Cleanup(func() { resourcePackSets = previous })
	bytes := []byte("expected")
	digest := sha256.Sum256(bytes)
	resourcePackSets = func() map[string]ResourceSet {
		return map[string]ResourceSet{"synthetic": {SourceCommit: "0123456789012345678901234567890123456789", Artifacts: []Artifact{{Name: "model.bin", URL: "https://example.invalid/model.bin", SHA256: hex.EncodeToString(digest[:]), Size: uint64(len(bytes))}}}}
	}
	state := t.TempDir()
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "model.bin"), []byte("wrong"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := AdoptResourcePack(state, "synthetic", source); err == nil {
		t.Fatal("integrity failure was accepted")
	}
	if _, err := os.Stat(filepath.Join(source, "model.bin")); err != nil {
		t.Fatalf("source file was not restored: %v", err)
	}
}
