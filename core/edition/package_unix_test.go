//go:build unix

package edition

import (
	"os"
	"path/filepath"
	"testing"
)

// edition.rs:1284
func TestEditionAPackageMarkerDoesNotFollowASymlinkedLeaf(t *testing.T) {
	target := filepath.Join(t.TempDir(), PackageMarkerFile)
	editionTestWrite(t, target, `{"edition":"wubi"}`)
	marker := filepath.Join(t.TempDir(), PackageMarkerFile)
	if err := os.Symlink(target, marker); err != nil {
		t.Fatal(err)
	}
	if edition, err := DeclaredByPackage(marker); err == nil {
		t.Fatalf("symlinked marker read as %s", edition.ID)
	}
}

// A command started through a symbolic link on PATH finds the bundle the link points into (edition.rs:390-391).
func TestEditionAMacosBundleIsFoundThroughASymlinkedExecutable(t *testing.T) {
	contents := filepath.Join(t.TempDir(), "水杉五笔.app", "Contents")
	executable := filepath.Join(contents, "MacOS", "msime-mcp")
	editionTestWrite(t, executable, "")
	editionTestWrite(t, filepath.Join(contents, "Resources", PackageMarkerFile), `{"edition":"wubi"}`)
	link := filepath.Join(t.TempDir(), "bin", "msime")
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(executable, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	editionTestResetPackages(t, editionTestExecutableAt(link))
	if edition, err := OfMacosBundle(); err != nil || edition.ID != "wubi" {
		t.Fatalf("linked bundle: %v %v", edition, err)
	}
}

// A symbolic link in the record's place is neither read nor written through (edition.rs:458,472).
func TestEditionASymlinkedStateRecordIsRefused(t *testing.T) {
	stateRoot := t.TempDir()
	target := filepath.Join(t.TempDir(), "target")
	editionTestWrite(t, target, "wubi\n")
	path := filepath.Join(stateRoot, StateRecordFile)
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if got := editionTestRecorded(stateRoot); got != "<none>" {
		t.Fatalf("symlinked record read as %s", got)
	}
	if err := editionTestByID(t, "pinyin").RecordIn(stateRoot); err == nil {
		t.Fatal("recorded through a symlink")
	}
	if err := Full().RecordIn(stateRoot); err == nil {
		t.Fatal("full removed a symlinked record")
	}
	if contents, err := os.ReadFile(target); err != nil || string(contents) != "wubi\n" {
		t.Fatalf("target changed to %q, err %v", contents, err)
	}
}
