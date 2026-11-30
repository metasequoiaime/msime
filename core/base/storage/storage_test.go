package storage_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"msime/core/base/storage"
)

func TestPersistReplacingPublishesTheStagedContents(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "synthetic.json")
	if err := os.WriteFile(target, []byte(`{"revision":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(root, ".staged")
	if err := os.WriteFile(staged, []byte(`{"revision":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := storage.PersistReplacing(staged, target); err != nil {
		t.Fatal(err)
	}
	expectContents(t, target, `{"revision":2}`)
	expectEntries(t, root, 1)
}

func TestFailedStagingCreatePreservesExistingDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".staging-synthetic")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "sentinel"), []byte("synthetic-data"), 0o600); err != nil {
		t.Fatal(err)
	}
	staging, err := storage.NewStagingDirectory(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := staging.Create(); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("Create over an existing directory: %v", err)
	}
	staging.Close()
	expectContents(t, filepath.Join(path, "sentinel"), "synthetic-data")
}

func TestStagingDirectoryIsRemovedWithItsContents(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".staging-synthetic")
	staging, err := storage.NewStagingDirectory(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := staging.Create(); err != nil {
		t.Fatal(err)
	}
	if err := staging.CreateChild("nested"); err != nil {
		t.Fatal(err)
	}
	child, err := staging.OpenChild("nested")
	if err != nil {
		t.Fatal(err)
	}
	if err := child.WriteFile("file", []byte("synthetic")); err != nil {
		t.Fatal(err)
	}
	child.Close()
	if err := staging.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("staging directory still there: %v", err)
	}
}

func TestPrivateFileWriteReplacesAndLeavesNoTemporary(t *testing.T) {
	root := t.TempDir()
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	for _, contents := range []string{"first", "second"} {
		if err := directory.WriteFile("preferences.json", []byte(contents)); err != nil {
			t.Fatal(err)
		}
	}
	expectContents(t, filepath.Join(root, "preferences.json"), "second")
	expectEntries(t, root, 1)
	names, err := directory.ReadNames()
	if err != nil || len(names) != 1 || names[0] != "preferences.json" {
		t.Errorf("ReadNames = %v, %v", names, err)
	}
	file, err := storage.OpenPrivateFileIn(filepath.Join(root, "preferences.json"))
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
}

func TestStreamedWriteReportsItsSize(t *testing.T) {
	root := t.TempDir()
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	size, err := directory.WriteFileWith("snapshot.ndjson", func(file *os.File) error {
		_, err := file.Write(bytes.Repeat([]byte("x"), 4096))
		return err
	})
	if err != nil || size != 4096 {
		t.Fatalf("size %d, %v", size, err)
	}
	failure := errors.New("synthetic writer failure")
	if _, err := directory.WriteFileWith("snapshot.ndjson", func(*os.File) error { return failure }); !errors.Is(err, failure) {
		t.Fatalf("writer failure: %v", err)
	}
	if _, err := directory.WriteFileNoClobberWith("snapshot.ndjson", func(*os.File) error { return nil }); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("no-clobber over an existing file: %v", err)
	}
	expectEntries(t, root, 1)
}

func TestPrivateFileNoClobberPreservesFirstPublication(t *testing.T) {
	root := t.TempDir()
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	if published, err := directory.WriteFileNoClobber("anonymous-account.json", []byte("first")); err != nil || !published {
		t.Fatalf("first: %v, %v", published, err)
	}
	if published, err := directory.WriteFileNoClobber("anonymous-account.json", []byte("second")); err != nil || published {
		t.Fatalf("second: %v, %v", published, err)
	}
	expectContents(t, filepath.Join(root, "anonymous-account.json"), "first")
	expectEntries(t, root, 1)
}

func TestCreateDirectoryAndCheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b")
	if ok, err := storage.CreateDirectoryAndCheck(path); err != nil || !ok {
		t.Fatalf("CreateDirectoryAndCheck = %v, %v", ok, err)
	}
	if info, err := os.Lstat(path); err != nil || !info.IsDir() {
		t.Fatalf("not created: %v", err)
	}
}

func TestRefusesADirectoryAsAPrivateFile(t *testing.T) {
	if _, err := storage.OpenPrivateFile(t.TempDir()); err == nil {
		t.Error("a directory was opened as a private file")
	}
}

func expectContents(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s holds %q, want %q", path, got, want)
	}
}

func expectEntries(t *testing.T, directory string, want int) {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != want {
		t.Errorf("%s has %d entries, want %d: %v", directory, len(entries), want, entries)
	}
}
