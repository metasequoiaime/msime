//go:build unix

package storage_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"msime/core/base/pathtrust/pathtrusttest"
	"msime/core/base/storage"
)

func writeFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func openDirectory(t *testing.T, path string) *storage.Directory {
	t.Helper()
	directory, err := storage.OpenPrivateDirectory(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { directory.Close() })
	return directory
}

func expectMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s exists: %v", path, err)
	}
}

func expectMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s has mode %v, want %v", path, got, want)
	}
}

// moveAndPlantLink renames original away and puts a link to outside in its place, the swap a directory-bound handle has to survive.
func moveAndPlantLink(t *testing.T, root, original, outside string) string {
	t.Helper()
	moved := filepath.Join(root, "moved")
	if err := os.Rename(original, moved); err != nil {
		t.Fatal(err)
	}
	symlink(t, outside, original)
	return moved
}

func TestPrivateFileOpenRejectsASymlinkedLeaf(t *testing.T) {
	target := filepath.Join(t.TempDir(), "outside.json")
	writeFile(t, target, "synthetic-private-data")
	linked := filepath.Join(t.TempDir(), "private.json")
	symlink(t, target, linked)
	if _, err := storage.OpenPrivateFile(linked); err == nil {
		t.Error("OpenPrivateFile followed a link")
	}
	if _, err := storage.OpenPrivateFileIn(linked); err == nil {
		t.Error("OpenPrivateFileIn followed a link")
	}
}

func TestPrivateFileRemoveRejectsASymlinkedParent(t *testing.T) {
	outside := t.TempDir()
	target := filepath.Join(outside, "anonymous-session.json")
	writeFile(t, target, "synthetic-outside")
	linked := filepath.Join(t.TempDir(), "linked")
	if err := pathtrusttest.UntrustedSymlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	if storage.RemovePrivateFile(filepath.Join(linked, "anonymous-session.json")) == nil {
		t.Error("removal went through a planted link")
	}
	expectContents(t, target, "synthetic-outside")
}

func TestPrivateFileRemoveRejectsASymlinkedAncestor(t *testing.T) {
	outside := t.TempDir()
	nested := filepath.Join(outside, "nested")
	mkdir(t, nested)
	target := filepath.Join(nested, "anonymous-session.json")
	writeFile(t, target, "synthetic-outside")
	linked := filepath.Join(t.TempDir(), "linked")
	if err := pathtrusttest.UntrustedSymlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	if storage.RemovePrivateFile(filepath.Join(linked, "nested/anonymous-session.json")) == nil {
		t.Error("removal went through a planted link")
	}
	expectContents(t, target, "synthetic-outside")
}

func TestPrivateDirectoryRejectsAPlantedLink(t *testing.T) {
	outside := t.TempDir()
	linked := filepath.Join(t.TempDir(), "linked")
	if err := pathtrusttest.UntrustedSymlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.OpenPrivateDirectory(linked); !errors.Is(err, storage.ErrSymlinkDirectory) {
		t.Errorf("a planted link as the directory: %v", err)
	}
	if storage.ReplacePrivateFile(filepath.Join(linked, "session.json"), []byte("synthetic")) == nil {
		t.Error("a write went through a planted link")
	}
	expectMissing(t, filepath.Join(outside, "session.json"))
}

// Mimics Android's /data and the ancestors of an App Group container in the iOS sandbox: an ancestor with search permission only, below which the app's private directory must still open and take writes. Running as root bypasses the permission check, so the test tells the cases apart only as a normal user.
func TestPrivateDirectoryOpensBelowASearchOnlyAncestor(t *testing.T) {
	root := t.TempDir()
	ancestor := filepath.Join(root, "search-only")
	private := filepath.Join(ancestor, "private")
	if err := os.MkdirAll(private, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(ancestor, 0o111); err != nil {
		t.Fatal(err)
	}
	var written error
	directory, err := storage.OpenPrivateDirectory(private)
	if err == nil {
		written = directory.WriteFile("session.json", []byte("synthetic-session"))
		directory.Close()
	}
	read, readErr := storage.OpenPrivateFileIn(filepath.Join(private, "session.json"))
	if err := os.Chmod(ancestor, 0o700); err != nil {
		t.Fatal(err)
	}
	if err != nil || written != nil || readErr != nil {
		t.Fatalf("open %v, write %v, read %v", err, written, readErr)
	}
	read.Close()
	expectContents(t, filepath.Join(private, "session.json"), "synthetic-session")
}

func TestPrivateFileWriteStaysInAnOpenDirectoryAfterReplacement(t *testing.T) {
	root := t.TempDir()
	original, outside := filepath.Join(root, "original"), filepath.Join(root, "outside")
	mkdir(t, original)
	mkdir(t, outside)
	directory := openDirectory(t, original)
	moved := moveAndPlantLink(t, root, original, outside)
	if err := directory.WriteFile("session.json", []byte("synthetic-session")); err != nil {
		t.Fatal(err)
	}
	expectContents(t, filepath.Join(moved, "session.json"), "synthetic-session")
	expectMode(t, filepath.Join(moved, "session.json"), 0o600)
	expectMissing(t, filepath.Join(outside, "session.json"))
}

func TestPrivateFilePublishStaysInAnOpenDirectoryAfterReplacement(t *testing.T) {
	root := t.TempDir()
	original, outside := filepath.Join(root, "state"), filepath.Join(root, "outside")
	mkdir(t, original)
	mkdir(t, outside)
	directory := openDirectory(t, original)
	moved := moveAndPlantLink(t, root, original, outside)
	if err := directory.WriteFileWithMode("runtime-options.json", []byte("synthetic-options"), 0o640); err != nil {
		t.Fatal(err)
	}
	expectContents(t, filepath.Join(moved, "runtime-options.json"), "synthetic-options")
	expectMode(t, filepath.Join(moved, "runtime-options.json"), 0o640)
	expectMissing(t, filepath.Join(outside, "runtime-options.json"))
}

func TestPrivateFileNoClobberStaysInOpenDirectoryAfterReplacement(t *testing.T) {
	root := t.TempDir()
	original, outside := filepath.Join(root, "original"), filepath.Join(root, "outside")
	mkdir(t, original)
	mkdir(t, outside)
	directory := openDirectory(t, original)
	moved := moveAndPlantLink(t, root, original, outside)
	if published, err := directory.WriteFileNoClobber("anonymous-account.json", []byte("synthetic-identity")); err != nil || !published {
		t.Fatalf("%v, %v", published, err)
	}
	expectContents(t, filepath.Join(moved, "anonymous-account.json"), "synthetic-identity")
	expectMissing(t, filepath.Join(outside, "anonymous-account.json"))
}

func TestStagedPrivateFilePublishesInItsOriginalDirectory(t *testing.T) {
	root := t.TempDir()
	original, outside := filepath.Join(root, "original"), filepath.Join(root, "outside")
	mkdir(t, original)
	mkdir(t, outside)
	directory := openDirectory(t, original)
	staged, err := storage.NewStagedFile(directory)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := staged.File().Write([]byte("synthetic-snapshot")); err != nil {
		t.Fatal(err)
	}
	moved := moveAndPlantLink(t, root, original, outside)
	if err := staged.Persist("snapshot.ndjson"); err != nil {
		t.Fatal(err)
	}
	expectContents(t, filepath.Join(moved, "snapshot.ndjson"), "synthetic-snapshot")
	expectMissing(t, filepath.Join(outside, "snapshot.ndjson"))
	expectEntries(t, moved, 1)
}

func TestDiscardedStagedFileLeavesNothing(t *testing.T) {
	root := t.TempDir()
	staged, err := storage.NewStagedFile(openDirectory(t, root))
	if err != nil {
		t.Fatal(err)
	}
	staged.Discard()
	staged.Discard()
	expectEntries(t, root, 0)
}

func TestPrivateTreeRemoveStaysInAnOpenDirectory(t *testing.T) {
	root := t.TempDir()
	original, outside := filepath.Join(root, "original"), filepath.Join(root, "outside")
	mkdir(t, original)
	mkdir(t, outside)
	mkdir(t, filepath.Join(original, "nested"))
	writeFile(t, filepath.Join(original, "nested/file"), "synthetic")
	writeFile(t, filepath.Join(outside, "kept"), "synthetic")
	// A link inside the tree is removed, not followed.
	symlink(t, outside, filepath.Join(original, "nested/link"))
	directory := openDirectory(t, original)
	moved := moveAndPlantLink(t, root, original, outside)
	if err := directory.RemoveTree("nested"); err != nil {
		t.Fatal(err)
	}
	expectMissing(t, filepath.Join(moved, "nested"))
	expectContents(t, filepath.Join(outside, "kept"), "synthetic")
}

func TestDirectoryBoundRenameStaysOnOriginalInodeAfterPathReplacement(t *testing.T) {
	root := t.TempDir()
	live, moved, backup := filepath.Join(root, "live"), filepath.Join(root, "moved"), filepath.Join(root, "backup")
	mkdir(t, live)
	mkdir(t, backup)
	writeFile(t, filepath.Join(live, "marker"), "old")
	liveHandle := openDirectory(t, live)
	backupHandle := openDirectory(t, backup)
	if err := os.Rename(live, moved); err != nil {
		t.Fatal(err)
	}
	mkdir(t, live)
	if err := storage.Rename(liveHandle, "marker", backupHandle, "marker"); err != nil {
		t.Fatal(err)
	}
	expectMissing(t, filepath.Join(moved, "marker"))
	expectMissing(t, filepath.Join(live, "marker"))
	expectContents(t, filepath.Join(backup, "marker"), "old")
}

func TestDirectoryHandleOperations(t *testing.T) {
	root := t.TempDir()
	directory := openDirectory(t, root)
	if err := directory.CreateDirectory("child"); err != nil {
		t.Fatal(err)
	}
	expectMode(t, filepath.Join(root, "child"), 0o700)
	child, err := directory.OpenDirectory("child")
	if err != nil {
		t.Fatal(err)
	}
	clone, err := child.Clone()
	if err != nil {
		t.Fatal(err)
	}
	child.Close()
	if err := clone.WriteFile("file", []byte("synthetic")); err != nil {
		t.Fatal(err)
	}
	if err := clone.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := clone.RemoveFile("file"); err != nil {
		t.Fatal(err)
	}
	clone.Close()
	if err := directory.RemoveDirectory("child"); err != nil {
		t.Fatal(err)
	}
	symlink(t, root, filepath.Join(root, "link"))
	if _, err := directory.OpenDirectory("link"); err == nil {
		t.Error("OpenDirectory followed a link")
	}
	if _, err := directory.OpenFile("link"); err == nil {
		t.Error("OpenFile followed a link")
	}
	opened, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	adopted, err := storage.DirectoryFromFile(opened)
	if err != nil {
		t.Fatal(err)
	}
	if names, err := adopted.ReadNames(); err != nil || len(names) != 1 || names[0] != "link" {
		t.Errorf("ReadNames = %v, %v", names, err)
	}
	adopted.Close()
	file, err := os.Open(filepath.Join(root, "link"))
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	regular := filepath.Join(root, "regular")
	writeFile(t, regular, "synthetic")
	file, err = os.Open(regular)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := storage.DirectoryFromFile(file); !errors.Is(err, storage.ErrNotDirectory) {
		t.Errorf("DirectoryFromFile on a regular file: %v", err)
	}
	file.Close()
}

func TestPrivateReadWriteOpenRejectsASymlinkedLeaf(t *testing.T) {
	target := filepath.Join(t.TempDir(), "outside.json")
	writeFile(t, target, "synthetic-private-data")
	linked := filepath.Join(t.TempDir(), "private.json")
	symlink(t, target, linked)
	if _, err := storage.OpenPrivateReadWriteFile(linked); err == nil {
		t.Error("followed a link")
	}
	expectContents(t, target, "synthetic-private-data")
}

func mkfifo(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS == "android" {
		// The Rust tests are ignored on Android for the same reason: adb shell's SELinux domain may not create FIFOs (fifo_file create is denied).
		t.Skip("adb shell may not create FIFOs on Android")
	}
	if out, err := exec.Command("mkfifo", path).CombinedOutput(); err != nil {
		t.Fatalf("mkfifo: %v %s", err, out)
	}
}

func TestPrivateReadWriteOpenRejectsAFIFO(t *testing.T) {
	path := filepath.Join(t.TempDir(), "partial-download")
	mkfifo(t, path)
	if _, err := storage.OpenPrivateReadWriteFile(path); err == nil {
		t.Error("a FIFO was opened")
	}
}

func TestRejectsExistingAndMissingPathsBelowASymlinkedAncestor(t *testing.T) {
	outside := t.TempDir()
	realRoot := filepath.Join(t.TempDir(), "real")
	mkdir(t, realRoot)
	linked := filepath.Join(realRoot, "linked")
	if err := pathtrusttest.UntrustedSymlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(outside, "existing.json"), "synthetic")
	if storage.RejectSymlink(filepath.Join(linked, "existing.json")) == nil {
		t.Error("an existing path below a planted link was accepted")
	}
	if _, err := storage.CreateDirectoryAndCheck(filepath.Join(linked, "new-directory")); err == nil {
		t.Error("a directory was created below a planted link")
	}
	expectMissing(t, filepath.Join(outside, "new-directory"))
}

func TestAllowsMissingPathsBelowMacOSSystemAliases(t *testing.T) {
	base := "/tmp"
	if runtime.GOOS != "darwin" {
		// Elsewhere the temporary directory is reached without a system alias.
		base = os.TempDir()
	}
	parent, err := os.MkdirTemp(base, "msime-storage-alias-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(parent)
	path := filepath.Join(parent, "missing", "below")
	if ok, err := storage.CreateDirectoryAndCheck(path); err != nil || !ok {
		t.Fatalf("CreateDirectoryAndCheck = %v, %v", ok, err)
	}
	directory, err := storage.OpenPrivateDirectory(path)
	if err != nil {
		t.Fatalf("OpenPrivateDirectory through the alias: %v", err)
	}
	directory.Close()
}

func TestRefusesASymlinkedLockLeaf(t *testing.T) {
	for name, open := range map[string]func(string) (*os.File, error){
		"OpenLockFile":                 storage.OpenLockFile,
		"OpenPrivateLockFile":          storage.OpenPrivateLockFile,
		"OpenExistingLockFileReadOnly": storage.OpenExistingLockFileReadOnly,
	} {
		target := filepath.Join(t.TempDir(), "outside.lock")
		writeFile(t, target, "synthetic-lock-target")
		linked := filepath.Join(t.TempDir(), "state.lock")
		symlink(t, target, linked)
		if _, err := open(linked); err == nil {
			t.Errorf("%s followed a link", name)
		}
		expectContents(t, target, "synthetic-lock-target")
	}
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "outside.lock")
	writeFile(t, target, "synthetic-lock-target")
	symlink(t, target, filepath.Join(root, "state.lock"))
	if _, err := openDirectory(t, root).OpenLockFile("state.lock"); err == nil {
		t.Error("Directory.OpenLockFile followed a link")
	}
}

func TestRefusesAHardLinkedPrivateFile(t *testing.T) {
	target := filepath.Join(t.TempDir(), "outside.json")
	writeFile(t, target, "synthetic-private-target")
	root := t.TempDir()
	linked := filepath.Join(root, "state.json")
	if err := os.Link(target, linked); err != nil {
		t.Fatal(err)
	}
	if err := pathtrusttest.OpenToOtherUsers(root); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.OpenPrivateFile(linked); !errors.Is(err, storage.ErrNotRegular) {
		t.Errorf("OpenPrivateFile: %v", err)
	}
	if _, err := openDirectory(t, root).OpenFile("state.json"); !errors.Is(err, storage.ErrNotRegular) {
		t.Errorf("Directory.OpenFile: %v", err)
	}
}

// In a directory only its owner can write, a multi-link file was made by root or by the user (Nix store deduplication, a cp -al backup) and opens read-only as usual.
func TestReadsAHardLinkedFileInAClosedDirectory(t *testing.T) {
	root := t.TempDir()
	if err := pathtrusttest.CloseToOtherUsers(root); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(root, "edition.json")
	writeFile(t, original, "synthetic-edition")
	if err := os.Link(original, filepath.Join(root, "deduplicated.json")); err != nil {
		t.Fatal(err)
	}
	file, err := storage.OpenPrivateFile(original)
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	file, err = openDirectory(t, root).OpenFile("edition.json")
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	// A lock file is written, so it still needs a single link.
	if _, err := storage.OpenPrivateLockFile(filepath.Join(root, "deduplicated.json")); !errors.Is(err, storage.ErrNotLockFile) {
		t.Errorf("OpenPrivateLockFile: %v", err)
	}
}

func TestRefusesAHardLinkedPrivateLockLeaf(t *testing.T) {
	target := filepath.Join(t.TempDir(), "outside.lock")
	writeFile(t, target, "synthetic-private-lock-target")
	root := t.TempDir()
	if err := os.Link(target, filepath.Join(root, "state.lock")); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.OpenPrivateLockFile(filepath.Join(root, "state.lock")); !errors.Is(err, storage.ErrNotLockFile) {
		t.Errorf("OpenPrivateLockFile: %v", err)
	}
	if _, err := openDirectory(t, root).OpenLockFile("state.lock"); !errors.Is(err, storage.ErrNotLockFile) {
		t.Errorf("Directory.OpenLockFile: %v", err)
	}
}

func TestRefusesAFIFOLockLeaf(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.lock")
	mkfifo(t, path)
	if _, err := storage.OpenLockFile(path); !errors.Is(err, storage.ErrNotLockFile) {
		t.Errorf("OpenLockFile: %v", err)
	}
	if _, err := storage.OpenPrivateLockFile(path); !errors.Is(err, storage.ErrNotLockFile) {
		t.Errorf("OpenPrivateLockFile: %v", err)
	}
}

func TestPrivateLockFilesAreCreatedOwnerOnly(t *testing.T) {
	root := t.TempDir()
	file, err := storage.OpenPrivateLockFile(filepath.Join(root, "a.lock"))
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	expectMode(t, filepath.Join(root, "a.lock"), 0o600)
	file, err = openDirectory(t, root).OpenLockFile("b.lock")
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	expectMode(t, filepath.Join(root, "b.lock"), 0o600)
	if _, err := storage.OpenExistingLockFileReadOnly(filepath.Join(root, "missing.lock")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing lock file: %v", err)
	}
	file, err = storage.OpenExistingLockFileReadOnly(filepath.Join(root, "a.lock"))
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
}
