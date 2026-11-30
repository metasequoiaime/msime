//go:build unix

package history

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/pathtrust/pathtrusttest"
	"msime/core/base/storage"
)

// The #[cfg(unix)] tests of crates/client-core/src/clipboard.rs.

func historyTryExclusive(t *testing.T, file *os.File) bool {
	t.Helper()
	locked, err := filelock.TryLockExclusive(file)
	if err != nil {
		t.Fatal(err)
	}
	return locked
}

// finished_scope_releases_inherited_lock, with file_lock::testing::assert_finished_scope_releases_lock inlined: a copy of the locked descriptor, such as a child process inherits, must not keep the writer lock once the scope has ended.
func TestClipboardHistoryFinishedScopeReleasesInheritedLock(t *testing.T) {
	root := t.TempDir()
	store := Open(filepath.Join(root, "history.json"))
	held, err := store.lockWriter()
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := unix.Dup(int(held.File().Fd()))
	if err != nil {
		t.Fatal(err)
	}
	inherited := os.NewFile(uintptr(duplicate), "inherited")
	lockPath := filepath.Join(root, "history.json.lock")
	contender, err := storage.OpenPrivateLockFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer contender.Close()
	if historyTryExclusive(t, contender) {
		t.Fatal("the contender got the lock while the scope held it")
	}
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
	if !historyTryExclusive(t, contender) {
		t.Fatal("a copy of the old descriptor kept the lock after the scope ended")
	}
	inherited.Close()
	next, err := storage.OpenPrivateLockFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if historyTryExclusive(t, next) {
		t.Fatal("next got the lock the contender holds")
	}
	if err := filelock.Unlock(contender); err != nil {
		t.Fatal(err)
	}
	if !historyTryExclusive(t, next) {
		t.Fatal("next did not get the released lock")
	}
	if err := filelock.Unlock(next); err != nil {
		t.Fatal(err)
	}
}

// replacement_history_is_owner_only
func TestClipboardHistoryReplacementHistoryIsOwnerOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	if err := os.WriteFile(path, []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	store := Open(path)
	historyOK(t)(store.Push("synthetic-private"))
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("mode %o, want 600", mode)
	}
}

// rejects_symlinked_history_paths
func TestClipboardHistoryRejectsSymlinkedHistoryPaths(t *testing.T) {
	target := t.TempDir()
	parent := t.TempDir()
	linkedRoot := filepath.Join(parent, "user-data")
	if err := pathtrusttest.UntrustedSymlink(target, linkedRoot); err != nil {
		t.Fatal(err)
	}
	linked := Open(filepath.Join(linkedRoot, "history.json"))
	if err := linked.Load(); !errors.Is(err, pathtrust.ErrSymlink) {
		t.Fatalf("load below a linked directory = %v, want a symlink refusal", err)
	}
	if historyExists(filepath.Join(target, "history.json")) {
		t.Fatal("a history appeared behind the link")
	}

	root := t.TempDir()
	path := filepath.Join(root, "history.json")
	outside := filepath.Join(t.TempDir(), "history.json")
	if err := os.WriteFile(outside, []byte(`["synthetic outside"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := pathtrusttest.UntrustedSymlink(outside, path); err != nil {
		t.Fatal(err)
	}
	store := Open(path)
	if err := store.Load(); !errors.Is(err, pathtrust.ErrSymlink) {
		t.Fatalf("load of a linked file = %v, want a symlink refusal", err)
	}
	if _, err := store.Push("synthetic rejected"); err == nil {
		t.Fatal("push through a linked file succeeded")
	}
}

// clear_does_not_follow_a_parent_replaced_after_locking
func TestClipboardHistoryClearDoesNotFollowAParentReplacedAfterLocking(t *testing.T) {
	root := t.TempDir()
	live := filepath.Join(root, "user-data")
	if err := os.Mkdir(live, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	outsidePath := filepath.Join(outside, "history.json")
	if err := os.WriteFile(outsidePath, []byte(`["synthetic outside"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := Open(filepath.Join(live, "history.json"))
	moved := filepath.Join(root, "moved")
	err := store.clearWith(func() {
		if err := os.Rename(live, moved); err != nil {
			t.Fatal(err)
		}
		if err := pathtrusttest.UntrustedSymlink(outside, live); err != nil {
			t.Fatal(err)
		}
	})
	if err == nil {
		t.Fatal("clear through a replaced parent succeeded")
	}
	if got := string(historyRead(t, outsidePath)); got != `["synthetic outside"]` {
		t.Fatalf("the outside file became %q", got)
	}
}
