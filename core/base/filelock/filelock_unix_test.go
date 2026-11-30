//go:build unix

package filelock_test

import (
	"os"
	"testing"

	"golang.org/x/sys/unix"

	"msime/core/base/filelock"
)

// duplicate makes a second descriptor of the same open file description, as a descriptor inherited by a child or duplicated elsewhere would be.
func duplicate(t *testing.T, file *os.File) *os.File {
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

func finishedScopeReleasesLock(t *testing.T, held *filelock.Scoped, inherited *os.File, path string) {
	t.Helper()
	contender := openLock(t, path)
	defer contender.Close()
	if tryExclusive(t, contender) {
		t.Fatal("the held lock was taken")
	}
	held.Release()
	if !tryExclusive(t, contender) {
		t.Fatal("an old descriptor copy kept the lock after its scope ended")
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
	if !tryExclusive(t, next) {
		t.Fatal("the lock was not free after the contender unlocked")
	}
	if err := filelock.Unlock(next); err != nil {
		t.Fatal(err)
	}
}
