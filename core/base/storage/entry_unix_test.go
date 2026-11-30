//go:build unix

package storage_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestStatEntryStaysBoundAndDoesNotFollowLinks(t *testing.T) {
	root := t.TempDir()
	original, outside := filepath.Join(root, "original"), filepath.Join(root, "outside")
	mkdir(t, original)
	mkdir(t, outside)
	writeFile(t, filepath.Join(original, "file"), "synthetic")
	writeFile(t, filepath.Join(outside, "file"), "different synthetic bytes")
	mkdir(t, filepath.Join(original, "child"))
	symlink(t, filepath.Join(outside, "file"), filepath.Join(original, "link"))
	symlink(t, filepath.Join(outside, "missing"), filepath.Join(original, "dangling"))
	if err := os.Chmod(filepath.Join(original, "file"), 0); err != nil {
		t.Fatal(err)
	}
	directory := openDirectory(t, original)
	moveAndPlantLink(t, root, original, outside)
	for _, tc := range []struct {
		name string
		kind fs.FileMode
	}{{"file", 0}, {"child", fs.ModeDir}, {"link", fs.ModeSymlink}, {"dangling", fs.ModeSymlink}} {
		info, err := directory.StatEntry(tc.name)
		if err != nil || info.Type != tc.kind {
			t.Fatalf("%s: %+v, %v", tc.name, info, err)
		}
		if tc.name == "file" && info.Size != int64(len("synthetic")) {
			t.Fatalf("read metadata through replaced parent: %+v", info)
		}
	}
	if _, err := directory.StatEntry("missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing entry: %v", err)
	}
}
