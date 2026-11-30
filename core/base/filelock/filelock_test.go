package filelock_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/core/base/filelock"
	"msime/core/base/storage"
)

func openLock(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := storage.OpenPrivateLockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func tryExclusive(t *testing.T, file *os.File) bool {
	t.Helper()
	locked, err := filelock.TryLockExclusive(file)
	if err != nil {
		t.Fatal(err)
	}
	return locked
}

// A lock that is released within the grace is taken; a lock held for long is still reported as contention. The latter is the product's meaning and must not turn into an endless wait because of the retries.
func TestGraceWaitsForALockAboutToBeReleasedAndStillReportsRealContention(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lease")
	holder := openLock(t, path)
	if !tryExclusive(t, holder) {
		t.Fatal("the first lock was refused")
	}
	waiter := openLock(t, path)
	defer waiter.Close()
	started := time.Now()
	if locked, err := filelock.TryLockExclusiveWithGrace(waiter); err != nil || locked {
		t.Fatalf("a held lock was taken: %v, %v", locked, err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("the grace must be bounded, took %v", elapsed)
	}
	released := make(chan struct{})
	go func() {
		time.Sleep(15 * time.Millisecond)
		holder.Close()
		close(released)
	}()
	if locked, err := filelock.TryLockExclusiveWithGrace(waiter); err != nil || !locked {
		t.Fatalf("a lock released within the grace was not taken: %v, %v", locked, err)
	}
	<-released
}

func TestScopedLockAcquisitionPreservesContentionAndReleasesEachMode(t *testing.T) {
	acquire := map[string]func(*os.File) (*filelock.Scoped, error){
		"Exclusive":             filelock.Exclusive,
		"TryExclusive":          filelock.TryExclusive,
		"TryExclusiveWithGrace": filelock.TryExclusiveWithGrace,
	}
	for name, lock := range acquire {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "scope.lock")
			held, err := lock(openLock(t, path))
			if err != nil || held == nil {
				t.Fatalf("%v, %v", held, err)
			}
			inherited := duplicate(t, held.File())
			if scoped, err := filelock.TryExclusive(openLock(t, path)); err != nil || scoped != nil {
				t.Fatalf("a held lock was taken: %v", err)
			}
			if scoped, err := filelock.TryExclusiveWithGrace(openLock(t, path)); err != nil || scoped != nil {
				t.Fatalf("a held lock was taken with grace: %v", err)
			}
			finishedScopeReleasesLock(t, held, inherited, path)
		})
	}
}

func TestScopedLockIsReleasedWhenAPanicUnwinds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scope.lock")
	var inherited *os.File
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("no panic")
			}
		}()
		held, err := filelock.Exclusive(openLock(t, path))
		if err != nil {
			t.Fatal(err)
		}
		defer held.Release()
		inherited = duplicate(t, held.File())
		panic("synthetic scoped lock unwind")
	}()
	contender := openLock(t, path)
	defer contender.Close()
	if !tryExclusive(t, contender) {
		t.Fatal("the lock outlived its scope through a duplicated descriptor")
	}
	inherited.Close()
	next := openLock(t, path)
	defer next.Close()
	if tryExclusive(t, next) {
		t.Fatal("the contender's lock was not exclusive")
	}
	if err := filelock.Unlock(contender); err != nil {
		t.Fatal(err)
	}
}

func TestSharedLocksCoexistAndExcludeTheExclusiveLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shared.lock")
	first, err := filelock.TryShared(openLock(t, path))
	if err != nil || first == nil {
		t.Fatalf("first shared: %v", err)
	}
	second, err := filelock.TryShared(openLock(t, path))
	if err != nil || second == nil {
		t.Fatalf("second shared: %v", err)
	}
	writer := openLock(t, path)
	defer writer.Close()
	if tryExclusive(t, writer) {
		t.Fatal("the exclusive lock was taken over shared locks")
	}
	first.Release()
	second.Release()
	if !tryExclusive(t, writer) {
		t.Fatal("the exclusive lock was refused after the shared locks went")
	}
	if scoped, err := filelock.TryShared(openLock(t, path)); err != nil || scoped != nil {
		t.Fatalf("a shared lock was taken over the exclusive lock: %v", err)
	}
	reader, err := storage.OpenExistingLockFileReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	if locked, err := filelock.TryLockShared(reader); err != nil || locked {
		t.Fatalf("a read-only shared lock was taken over the exclusive lock: %v, %v", locked, err)
	}
	filelock.Unlock(writer)
	if locked, err := filelock.TryLockShared(reader); err != nil || !locked {
		t.Fatalf("a read-only descriptor could not take the shared lock: %v, %v", locked, err)
	}
	reader.Close()
}

func TestExclusiveWaitsForTheHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wait.lock")
	held, err := filelock.Exclusive(openLock(t, path))
	if err != nil {
		t.Fatal(err)
	}
	acquired := make(chan *filelock.Scoped)
	go func() {
		waiter, err := filelock.Exclusive(openLock(t, path))
		if err != nil {
			t.Error(err)
		}
		acquired <- waiter
	}()
	select {
	case <-acquired:
		t.Fatal("Exclusive did not wait for the holder")
	case <-time.After(100 * time.Millisecond):
	}
	held.Release()
	select {
	case waiter := <-acquired:
		waiter.Release()
	case <-time.After(10 * time.Second):
		t.Fatal("Exclusive did not return after the holder released")
	}
	if err := held.Release(); err != nil {
		t.Fatalf("a second Release: %v", err)
	}
}
