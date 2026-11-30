//go:build unix

package docfile_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"msime/core/base/filelock"
	"msime/core/base/storage"
	"msime/core/prefs/internal/docfile"
)

// docfileDirectoryWritable reports whether the permission bits stop this process writing directory; running as root they do not, and the tests that rely on them have nothing to observe, as in Rust.
func docfileDirectoryWritable(t *testing.T, directory string) bool {
	t.Helper()
	probe := filepath.Join(directory, "probe")
	file, err := os.OpenFile(probe, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false
	}
	file.Close()
	os.Remove(probe)
	return true
}

func docfileChmod(t *testing.T, path string, mode fs.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// rust: preferences/tests.rs::stale_sweep_does_not_follow_a_replaced_directory
func TestDocfileStaleSweepDoesNotFollowAReplacedDirectory(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "preferences")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	abandoned := filepath.Join(outside, ".tmpOutside")
	if err := os.WriteFile(abandoned, []byte("synthetic outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	docfileAge(t, abandoned, 48*time.Hour)

	if err := os.Rename(directory, filepath.Join(root, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, directory); err != nil {
		t.Fatal(err)
	}

	docfile.SweepStaleTemporaries(directory, time.Now())

	if _, err := os.Lstat(abandoned); err != nil {
		t.Fatalf("the sweep followed the symbolic link: %v", err)
	}
}

// rust: preferences/tests.rs::recovery_backup_does_not_follow_a_symlinked_directory
func TestDocfileRecoveryBackupDoesNotFollowASymlinkedDirectory(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "preferences")
	outside := t.TempDir()
	if err := os.Symlink(outside, directory); err != nil {
		t.Fatal(err)
	}
	store := docfileNewStore(t, directory)
	if _, err := store.WriteBackup([]byte("synthetic damaged preferences"), time.Now()); err == nil {
		t.Fatal("the backup was written through a symbolic link")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("the link's target holds %v", entries)
	}
}

// rust: preferences/tests.rs::preference_store_rejects_a_symlinked_directory_without_writing_through_it
func TestDocfileRejectsASymlinkedDirectoryWithoutWritingThroughIt(t *testing.T) {
	target := t.TempDir()
	directory := filepath.Join(t.TempDir(), "preferences")
	if err := os.Symlink(target, directory); err != nil {
		t.Fatal(err)
	}
	store := docfileNewStore(t, directory)
	if guard, err := store.ReadLock(); err == nil {
		guard.Release()
		t.Fatal("ReadLock went ahead in a symlinked directory")
	}
	if guard, err := store.Lock(); err == nil {
		guard.Release()
		t.Fatal("Lock went ahead in a symlinked directory")
	}
	if err := store.Write([]byte("{}")); err == nil {
		t.Fatal("Write went through a symbolic link")
	}
	if entries, _ := os.ReadDir(target); len(entries) != 0 {
		t.Fatalf("the link's target holds %v", entries)
	}
}

// rust: preferences/tests.rs::preference_store_rejects_a_symlinked_document
func TestDocfileRejectsASymlinkedDocument(t *testing.T) {
	directory := t.TempDir()
	outside := filepath.Join(t.TempDir(), "preferences.json")
	if err := os.WriteFile(outside, []byte(`{"formatVersion":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := docfileNewStore(t, directory)
	if err := os.Symlink(outside, store.Path()); err != nil {
		t.Fatal(err)
	}
	_, _, err := store.Read()
	if !errors.Is(err, docfile.ErrNotRegularDocument) {
		t.Fatalf("Read = %v, want ErrNotRegularDocument", err)
	}
	if _, err := store.ReadExisting(); err == nil || errors.Is(err, docfile.ErrDocumentTooLarge) {
		t.Fatalf("ReadExisting = %v, want a storage failure", err)
	}
}

// 文件层的补充回归；完整的恢复用例由 TestRecoverLeavesTheOriginalWhenTheBackupCannotBeWritten 覆盖。
func TestDocfileBackupFailsWithoutTouchingTheOriginal(t *testing.T) {
	directory := t.TempDir()
	store := docfileNewStore(t, directory)
	damaged := []byte(`{"format_version":`)
	if err := os.WriteFile(store.Path(), damaged, 0o600); err != nil {
		t.Fatal(err)
	}
	// Create the lock file while the directory is still writable.
	docfileLock(t, store).Release()
	docfileChmod(t, directory, 0o555)
	defer os.Chmod(directory, 0o755)
	if docfileDirectoryWritable(t, directory) {
		return
	}
	guard := docfileLock(t, store)
	_, err := store.WriteBackup(damaged, time.Now())
	guard.Release()
	docfileChmod(t, directory, 0o755)
	if err == nil || errors.Is(err, docfile.ErrDocumentTooLarge) {
		t.Fatalf("WriteBackup = %v, want a storage failure", err)
	}
	if on, _ := os.ReadFile(store.Path()); string(on) != string(damaged) {
		t.Fatalf("the original changed to %q", on)
	}
	if backups := docfileBackups(t, directory); len(backups) != 0 {
		t.Fatalf("backups = %q", backups)
	}
}

// rust: preferences/tests.rs::finished_scope_releases_inherited_lock
func TestDocfileFinishedScopeReleasesInheritedLock(t *testing.T) {
	directory := t.TempDir()
	store := docfileNewStore(t, directory)
	held := docfileLock(t, store)
	inherited := docfileDuplicate(t, held.File())
	path := store.LockPath()

	contender := docfileOpenLock(t, path)
	defer contender.Close()
	if docfileTryExclusive(t, contender) {
		t.Fatal("the held lock was taken")
	}
	held.Release()
	if !docfileTryExclusive(t, contender) {
		t.Fatal("an old descriptor copy kept the lock after its scope ended")
	}
	inherited.Close()
	next := docfileOpenLock(t, path)
	defer next.Close()
	if docfileTryExclusive(t, next) {
		t.Fatal("the contender's lock was not exclusive")
	}
	if err := filelock.Unlock(contender); err != nil {
		t.Fatal(err)
	}
	if !docfileTryExclusive(t, next) {
		t.Fatal("the lock was not free after the contender unlocked")
	}
	if err := filelock.Unlock(next); err != nil {
		t.Fatal(err)
	}
}

// docfileDuplicate makes a second descriptor of the same open file description, as one inherited by a child would be.
func docfileDuplicate(t *testing.T, file *os.File) *os.File {
	t.Helper()
	conn, err := file.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var fd int
	var dupErr error
	if err := conn.Control(func(raw uintptr) { fd, dupErr = unix.FcntlInt(raw, unix.F_DUPFD_CLOEXEC, 0) }); err != nil {
		t.Fatal(err)
	}
	if dupErr != nil {
		t.Fatal(dupErr)
	}
	return os.NewFile(uintptr(fd), file.Name())
}

func docfileOpenLock(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := storage.OpenLockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func docfileTryExclusive(t *testing.T, file *os.File) bool {
	t.Helper()
	locked, err := filelock.TryLockExclusive(file)
	if err != nil {
		t.Fatal(err)
	}
	return locked
}

// 文件层的补充回归；完整的只读偏好用例由 TestRuntimePreferencesAreReadableFromADirectoryThatCannotBeWritten 覆盖。
func TestDocfilePreferencesAreReadableFromADirectoryThatCannotBeWritten(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "MSIME")
	memory := &docfile.LocklessDirectories{}
	store := docfile.NewWithLocklessMemory(directory, memory)
	docfileWrite(t, store, []byte(docfileValidDocument))

	docfileChmod(t, store.LockPath(), 0o444)
	docfileChmod(t, directory, 0o555)
	defer os.Chmod(directory, 0o755)
	defer os.Chmod(store.LockPath(), 0o600)
	enforced := !docfileDirectoryWritable(t, directory)

	readGuard, readErr := store.ReadLock()
	read, present, err := store.Read()
	readGuard.Release()
	writeGuard, writeErr := store.Lock()
	writeGuard.Release()
	docfileChmod(t, directory, 0o755)
	docfileChmod(t, store.LockPath(), 0o600)
	if !enforced {
		return
	}
	if readErr != nil || readGuard.Locked() {
		t.Fatalf("ReadLock = %v, locked %v; want a read without the lock", readErr, readGuard.Locked())
	}
	if err != nil || !present || string(read) != docfileValidDocument {
		t.Fatalf("Read = %q, %v, %v", read, present, err)
	}
	if writeErr == nil || !errors.Is(writeErr, fs.ErrPermission) {
		t.Fatalf("Lock = %v, want a permission failure", writeErr)
	}

	// The directory is remembered: with the permissions back, this memory still reads without trying the lock, and a fresh one takes it.
	again, err := store.ReadLock()
	if err != nil || again.Locked() {
		t.Fatalf("ReadLock of a remembered directory = %v, locked %v", err, again.Locked())
	}
	fresh, err := docfileNewStore(t, directory).ReadLock()
	if err != nil || !fresh.Locked() {
		t.Fatalf("ReadLock with a fresh memory = %v, locked %v", err, fresh.Locked())
	}
	fresh.Release()

	// A directory that is not there and cannot be made reads as missing, without an error.
	docfileChmod(t, root, 0o555)
	defer os.Chmod(root, 0o755)
	absent := docfileNewStore(t, filepath.Join(root, "absent"))
	guard, lockErr := absent.ReadLock()
	_, present, err = absent.Read()
	docfileChmod(t, root, 0o755)
	if lockErr != nil || guard.Locked() {
		t.Fatalf("ReadLock of an uncreatable directory = %v", lockErr)
	}
	if err != nil || present {
		t.Fatalf("Read of an uncreatable directory = %v, %v", present, err)
	}
}

func TestDocfileWritesTheDocumentOwnerOnly(t *testing.T) {
	directory := t.TempDir()
	store := docfileNewStore(t, directory)
	docfileWrite(t, store, []byte(docfileValidDocument))
	info, err := os.Lstat(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("document mode = %v, want 0600", info.Mode().Perm())
	}
	backup, err := store.WriteBackup([]byte("damaged"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	info, err = os.Lstat(backup)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("backup mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestDocfileSweepLeavesStagedLinksAndFIFOsAlone(t *testing.T) {
	directory := t.TempDir()
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	docfileAge(t, target, 48*time.Hour)
	link := filepath.Join(directory, ".tmpLink")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(directory, ".tmpFIFO")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	docfileAge(t, fifo, 48*time.Hour)
	docfile.SweepStaleTemporaries(directory, time.Now())
	for _, path := range []string{link, fifo, target} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatalf("%s was removed: %v", path, err)
		}
	}
}
