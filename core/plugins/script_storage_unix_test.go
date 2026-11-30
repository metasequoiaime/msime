//go:build unix

package plugins

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScriptStorageConcurrentClearWinsBeforeBlockedWriter(t *testing.T) {
	root, store := storageFixture(t, true, []string{"persist_data"}, 7)
	if saved, err := store.Write("synthetic", 7, []byte("synthetic-old")); !saved || err != nil {
		t.Fatal(saved, err)
	}
	write, err := LockRootWrite(root)
	if err != nil {
		t.Fatal(err)
	}
	defer write.Close()
	started := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		close(started)
		saved, err := store.Write("synthetic", 7, []byte("synthetic-stale"))
		if saved {
			result <- os.ErrExist
			return
		}
		result <- err
	}()
	<-started
	select {
	case err := <-result:
		t.Fatalf("writer passed the held plugin root lock: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	if _, err := ClearScriptData(write.Directory, "synthetic", true); err != nil {
		t.Fatal(err)
	}
	if err := write.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("writer did not finish after plugin lock release")
	}
	data, epoch, err := store.Read("synthetic")
	if err != nil || len(data) != 0 || epoch != 8 {
		t.Fatal("blocked writer revived cleared data", len(data), epoch, err)
	}
}

func TestScriptStorageLockedWriteStaysInOpenedRoot(t *testing.T) {
	root, store := storageFixture(t, true, []string{"persist_data"}, 7)
	write, err := LockRootWrite(root)
	if err != nil {
		t.Fatal(err)
	}
	defer write.Close()
	moved := root + "-moved"
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(moved) })
	outside := t.TempDir()
	if err := os.Symlink(outside, root); err != nil {
		t.Fatal(err)
	}
	if saved, err := writeScriptStorage(write.Directory, "synthetic", 7, []byte("synthetic-original")); !saved || err != nil {
		t.Fatal(saved, err)
	}
	if saved, err := store.Write("../invalid", 7, []byte("synthetic")); saved || err != nil {
		t.Fatal("invalid ID did not reject before acquiring locks", saved, err)
	}
	if err := write.Close(); err != nil {
		t.Fatal(err)
	}
	if saved, err := store.Write("synthetic", 7, []byte("synthetic-new")); saved || err == nil {
		t.Fatal("new writer followed a replaced root", saved, err)
	}
	data, err := os.ReadFile(filepath.Join(moved, ScriptDataDirectory, "synthetic.bin"))
	if err != nil || string(data) != "synthetic-original" {
		t.Fatal("write left the opened root", err)
	}
	info, err := os.Stat(filepath.Join(moved, ScriptDataDirectory, "synthetic.bin"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("storage file is not private", info, err)
	}
	info, err = os.Stat(filepath.Join(moved, ScriptDataDirectory))
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("new storage directory is not private", info, err)
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatal("storage followed external root", err)
	}
}
