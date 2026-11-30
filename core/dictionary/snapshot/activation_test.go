package snapshot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/storage"
)

func TestPublishActivationKeepsLocksAndNestedRoots(t *testing.T) {
	base := t.TempDir()
	active := activationFixture(t, filepath.Join(base, "active"))
	staged := activationFixture(t, filepath.Join(base, "staged"))

	for _, root := range active.ordered() {
		activationWrite(t, root.Path, "old", "old")
		activationWrite(t, root.Path, dictionaryAccessLockName, "live")
	}
	for _, root := range staged.ordered() {
		activationWrite(t, root.Path, "new", "new")
		activationWrite(t, root.Path, dictionaryAccessLockName, "staged")
	}
	activationWrite(t, active.Resources, "asset", "resources")
	activationWrite(t, active.UserData.Path, activationReceiptName, "previous")
	activationWrite(t, staged.UserData.Path, activationReceiptName, "completed")

	if err := PublishActivation(active, staged); err != nil {
		t.Fatal(err)
	}
	for _, root := range active.ordered() {
		activationExpect(t, root.Path, dictionaryAccessLockName, "live")
		activationExpect(t, root.Path, "new", "new")
		if _, err := os.Stat(filepath.Join(root.Path, "old")); !os.IsNotExist(err) {
			t.Fatalf("old entry remained: %v", err)
		}
	}
	activationExpect(t, active.Resources, "asset", "resources")
	activationExpect(t, active.UserData.Path, activationReceiptName, "completed")
	activationNoBackups(t, active)
}

func TestPublishActivationRollsBackAcrossRoots(t *testing.T) {
	base := t.TempDir()
	active := activationFixture(t, filepath.Join(base, "active"))
	staged := activationFixture(t, filepath.Join(base, "staged"))
	for _, root := range active.ordered() {
		activationWrite(t, root.Path, "data", "original")
	}
	for _, root := range staged.ordered() {
		activationWrite(t, root.Path, "data", "staged")
	}
	activationWrite(t, active.UserData.Path, activationReceiptName, "previous")
	activationWrite(t, staged.UserData.Path, activationReceiptName, "replacement")
	// 把一个活动子根放在缓存目录中。暂存缓存里的同名文件必须被拒绝。
	release := active.Dictionaries
	active.Dictionaries = activationOpenRoot(t, filepath.Join(active.Cache.Path, "protected"))
	activationWrite(t, active.Dictionaries.Path, "data", "original")
	activationWrite(t, staged.Cache.Path, "protected", "conflict")
	if err := PublishActivation(active, staged); err == nil {
		t.Fatal("activation accepted incoming data at a protected root")
	}
	for _, root := range active.ordered() {
		activationExpect(t, root.Path, "data", "original")
	}
	for _, root := range staged.ordered() {
		activationExpect(t, root.Path, "data", "staged")
	}
	activationExpect(t, release.Path, "data", "original")
	activationExpect(t, active.UserData.Path, activationReceiptName, "previous")
	activationExpect(t, staged.UserData.Path, activationReceiptName, "replacement")
	activationNoBackups(t, active)
}

func TestActivationKeepsOriginalWhenRollbackCannotMoveIt(t *testing.T) {
	root := activationOpenRoot(t, t.TempDir())
	activationWrite(t, root.Path, "old", "only copy")
	tx := activationTransaction{backupName: activationBackupPrefix + "fixture"}
	if err := tx.backup(root.Directory); err != nil {
		t.Fatal(err)
	}
	if err := tx.move(root.Directory, tx.backups[0].directory, "old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root.Path, "old"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := tx.finish(); err == nil {
		t.Fatal("rollback unexpectedly replaced a directory with a file")
	}
	activationExpect(t, filepath.Join(root.Path, tx.backupName), "old", "only copy")
}

func activationFixture(t *testing.T, base string) ActivationRoots {
	t.Helper()
	user := filepath.Join(base, "user")
	resources := filepath.Join(user, "assets")
	if err := os.MkdirAll(resources, 0o700); err != nil {
		t.Fatal(err)
	}
	resources, err := canonicalVersionPath(resources)
	if err != nil {
		t.Fatal(err)
	}
	return ActivationRoots{
		UserData:     activationOpenRoot(t, user),
		Cache:        activationOpenRoot(t, filepath.Join(base, "cache")),
		Dictionaries: activationOpenRoot(t, filepath.Join(user, "dictionaries", "generation")),
		Resources:    resources,
	}
}

func activationOpenRoot(t *testing.T, path string) ActivationRoot {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	path, err := canonicalVersionPath(path)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := storage.OpenPrivateDirectory(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dir.Close() })
	return ActivationRoot{Path: path, Directory: dir}
}

func activationWrite(t *testing.T, dir, name, value string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0o600); err != nil {
		t.Fatal(err)
	}
}

func activationExpect(t *testing.T, dir, name, expected string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || string(data) != expected {
		t.Fatalf("%s = %q, err = %v, want %q", name, data, err, expected)
	}
}

func activationNoBackups(t *testing.T, roots ActivationRoots) {
	t.Helper()
	for _, root := range roots.ordered() {
		names, err := root.Directory.ReadNames()
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			if strings.HasPrefix(name, activationBackupPrefix) {
				t.Fatalf("unused backup was retained: %s", name)
			}
		}
	}
}
