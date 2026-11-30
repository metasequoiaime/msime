package snapshot

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestStagingDirectoryDoesNotTouchActiveRoots(t *testing.T) {
	root := t.TempDir()
	makeDirectory := func(name string) string {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	paths := VersionPaths{
		Resources: makeDirectory("resources"), UserData: makeDirectory("user"),
		Cache: makeDirectory("cache"), Dictionaries: makeDirectory("user/dictionaries"),
	}
	for _, overlap := range []string{root, paths.Dictionaries, makeDirectory("user/staging")} {
		if _, _, err := CreateStagingDirectory(overlap, paths); !errors.Is(err, ErrInvalid) {
			t.Fatalf("overlap %q: %v", overlap, err)
		}
	}
	staging, discard, err := CreateStagingDirectory(makeDirectory("staging"), paths)
	if err != nil {
		t.Fatal(err)
	}
	generation := filepath.Join(staging, "generation")
	if err := os.Mkdir(generation, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := WriteActivationReceipt(generation, "b5d717a3-e45f-403e-8eda-b81176a07401"); err != nil {
		t.Fatal(err)
	}
	if got, err := readActivationGeneration(generation); got != "b5d717a3-e45f-403e-8eda-b81176a07401" || err != nil {
		t.Fatalf("receipt = %q, %v", got, err)
	}
	if err := discard(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(staging); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("staging still exists: %v", err)
	}
	if _, err := os.Stat(paths.Dictionaries); err != nil {
		t.Fatal(err)
	}
	if err := discard(); err != nil {
		t.Fatal(err)
	}
}
