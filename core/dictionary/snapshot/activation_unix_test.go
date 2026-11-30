//go:build unix

package snapshot

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPublishActivationUsesOpenedRootAfterPathReplacement(t *testing.T) {
	base := t.TempDir()
	active := activationFixture(t, filepath.Join(base, "active"))
	staged := activationFixture(t, filepath.Join(base, "staged"))
	activationWrite(t, active.UserData.Path, "before", "original")
	activationWrite(t, staged.UserData.Path, "after", "prepared")

	moved := filepath.Join(base, "original-user")
	if err := os.Rename(active.UserData.Path, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(active.UserData.Path, 0o700); err != nil {
		t.Fatal(err)
	}
	activationWrite(t, active.UserData.Path, "marker", "other directory")

	if err := PublishActivation(active, staged); err != nil {
		t.Fatal(err)
	}
	activationExpect(t, moved, "after", "prepared")
	activationExpect(t, active.UserData.Path, "marker", "other directory")
	if _, err := os.Stat(filepath.Join(active.UserData.Path, "after")); !os.IsNotExist(err) {
		t.Fatalf("published into the replacement path: %v", err)
	}
}

func TestActivationCleanupDoesNotRemoveAReplacedBackup(t *testing.T) {
	root := activationOpenRoot(t, t.TempDir())
	activationWrite(t, root.Path, "old", "original")
	tx := activationTransaction{backupName: activationBackupPrefix + "fixture"}
	if err := tx.backup(root.Directory); err != nil {
		t.Fatal(err)
	}
	if err := tx.move(root.Directory, tx.backups[0].directory, "old"); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root.Path, tx.backupName)
	if err := os.Rename(backup, filepath.Join(root.Path, "original-backup")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(backup, 0o700); err != nil {
		t.Fatal(err)
	}
	activationWrite(t, backup, "marker", "keep")
	tx.committed = true
	if err := tx.finish(); err != nil {
		t.Fatal(err)
	}
	activationExpect(t, backup, "marker", "keep")
}
