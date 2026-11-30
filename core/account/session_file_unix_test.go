//go:build unix

package account

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileSessionStorePrivatePermissionsAndSymlinks(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "account")
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	store := NewFileSessionStorage(directory, NativeLayout)
	if err := store.Save(syntheticSavedSession(t)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path string
		mode os.FileMode
	}{{directory, 0o700}, {filepath.Join(directory, AccountSessionFile), 0o600}} {
		info, err := os.Stat(c.path)
		if err != nil || info.Mode().Perm() != c.mode {
			t.Fatalf("private mode: %v", err)
		}
	}
	session := filepath.Join(directory, AccountSessionFile)
	if err := os.Chmod(session, 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); err != Storage {
		t.Fatalf("group-readable session accepted: %v", err)
	}
	if err := os.Remove(session); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(root, "synthetic-victim")
	if err := os.WriteFile(victim, []byte("synthetic-original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, session); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); err != Storage {
		t.Fatalf("symlink session accepted: %v", err)
	}
	if err := store.Save(syntheticSavedSession(t)); err != nil {
		t.Fatalf("atomic replacement of symlink: %v", err)
	}
	if data, err := os.ReadFile(victim); err != nil || string(data) != "synthetic-original" {
		t.Fatalf("write followed the symlink: %v", err)
	}
	linked := filepath.Join(root, "linked-account")
	if err := os.Symlink(directory, linked); err != nil {
		t.Fatal(err)
	}
	unsafe := NewFileSessionStorage(linked, NativeLayout)
	if _, err := unsafe.Load(); err != Storage {
		t.Fatalf("symlink directory read: %v", err)
	}
	if err := unsafe.Save(syntheticSavedSession(t)); err != Storage {
		t.Fatalf("symlink directory write: %v", err)
	}
	if err := unsafe.Clear(); err != Storage {
		t.Fatalf("symlink directory clear: %v", err)
	}
	if saved, err := store.Load(); err != nil || saved == nil {
		t.Fatalf("symlink clear removed the real session: %v", err)
	}
}
