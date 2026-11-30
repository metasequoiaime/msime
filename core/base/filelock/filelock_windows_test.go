package filelock_test

import (
	"os"
	"testing"

	"golang.org/x/sys/windows"

	"msime/core/base/filelock"
)

// duplicate makes a second handle to the same file object, as a handle inherited by a child would be.
func duplicate(t *testing.T, file *os.File) *os.File {
	t.Helper()
	conn, err := file.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var handle windows.Handle
	var dupErr error
	if err := conn.Control(func(raw uintptr) {
		process := windows.CurrentProcess()
		dupErr = windows.DuplicateHandle(process, windows.Handle(raw), process, &handle, 0, false, windows.DUPLICATE_SAME_ACCESS)
	}); err != nil {
		t.Fatal(err)
	}
	if dupErr != nil {
		t.Fatal(dupErr)
	}
	return os.NewFile(uintptr(handle), file.Name())
}

// finishedScopeReleasesLock on Windows: LockFileEx locks belong to the handle that took them, so a duplicated handle never held the lock and releasing the scope frees it.
func finishedScopeReleasesLock(t *testing.T, held *filelock.Scoped, inherited *os.File, path string) {
	t.Helper()
	contender := openLock(t, path)
	defer contender.Close()
	if tryExclusive(t, contender) {
		t.Fatal("the held lock was taken")
	}
	held.Release()
	if !tryExclusive(t, contender) {
		t.Fatal("the lock outlived its scope")
	}
	inherited.Close()
	if err := filelock.Unlock(contender); err != nil {
		t.Fatal(err)
	}
}
