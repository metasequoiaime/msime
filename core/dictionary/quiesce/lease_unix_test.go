//go:build unix

package quiesce

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/pathtrust/pathtrusttest"
)

// readLease is the Unix read_lease of the Rust tests (quiesce.rs:39-46): the parent opened as the lease opens the user directory, and the lease read below it.
func readLease(path string) (string, error) {
	parent, ok := pathtrust.Parent(path)
	if !ok {
		parent = "."
	}
	name, _ := pathtrust.FileName(path)
	directory, err := openLeaseDirectory(parent)
	if err != nil {
		return "", err
	}
	defer directory.Close()
	return readLeaseAt(directory, name)
}

// a_hard_linked_lease_is_ignored, quiesce.rs:578-589.
func TestQuiesceAHardLinkedLeaseIsIgnored(t *testing.T) {
	directory := t.TempDir()
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "lease")
	if err := os.WriteFile(outsideFile, []byte("synthetic\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(outsideFile, filepath.Join(directory, LeaseName)); err != nil {
		t.Fatal(err)
	}
	if err := pathtrusttest.OpenToOtherUsers(directory); err != nil {
		t.Fatal(err)
	}
	if current, err := readLease(filepath.Join(directory, LeaseName)); err == nil {
		t.Fatalf("a hard-linked lease was read: %q", current)
	}
	// A trusted directory does not make a hard-linked lease acceptable either: the lease is never a multi-link file.
	if err := pathtrusttest.CloseToOtherUsers(directory); err != nil {
		t.Fatal(err)
	}
	if current, err := readLease(filepath.Join(directory, LeaseName)); err == nil {
		t.Fatalf("a hard-linked lease was read below a trusted directory: %q", current)
	}
}

// a_hard_linked_lease_lock_is_rejected, quiesce.rs:591-602.
func TestQuiesceAHardLinkedLeaseLockIsRejected(t *testing.T) {
	directory := t.TempDir()
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "lock")
	if err := os.WriteFile(outsideFile, []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(outsideFile, filepath.Join(directory, LeaseLockName)); err != nil {
		t.Fatal(err)
	}
	handle, err := openLeaseDirectory(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	if lock, err := openLeaseLockAt(handle); err == nil {
		lock.Close()
		t.Fatal("a hard-linked lease lock was opened")
	}
	if lease, err := Acquire(directory); err == nil {
		lease.Release()
		t.Fatal("a lease was acquired over a hard-linked lock")
	}
}

// symlinked_user_data_is_rejected_without_writing_outside, quiesce.rs:631-642.
func TestQuiesceSymlinkedUserDataIsRejectedWithoutWritingOutside(t *testing.T) {
	target := t.TempDir()
	parent := t.TempDir()
	linked := filepath.Join(parent, "linked-user-data")
	if err := pathtrusttest.UntrustedSymlink(target, linked); err != nil {
		t.Fatal(err)
	}
	if lease, err := Acquire(linked); err == nil {
		lease.Release()
		t.Fatal("a lease was acquired through a symbolic link")
	}
	if quiesceExists(filepath.Join(target, LeaseName)) {
		t.Fatal("a lease was written through the link")
	}
}

// existing_lease_below_a_symlinked_parent_is_rejected, quiesce.rs:644-662.
func TestQuiesceExistingLeaseBelowASymlinkedParentIsRejected(t *testing.T) {
	target := t.TempDir()
	parent := t.TempDir()
	targetData := filepath.Join(target, "data")
	if err := os.Mkdir(targetData, 0o700); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(parent, "linked")
	if err := pathtrusttest.UntrustedSymlink(target, linked); err != nil {
		t.Fatal(err)
	}
	userData := filepath.Join(linked, "data")
	if err := os.WriteFile(filepath.Join(userData, LeaseName), []byte("synthetic\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if lease, err := Acquire(userData); err == nil {
		lease.Release()
		t.Fatal("a lease was acquired below a symbolic link")
	}
	if data, err := os.ReadFile(filepath.Join(targetData, LeaseName)); err != nil || string(data) != "synthetic\n" {
		t.Fatalf("the lease behind the link holds %q (%v)", data, err)
	}
	if Live(userData, time.Now()) {
		t.Fatal("Live read a lease below a symbolic link")
	}
}

// publishing_after_user_directory_replacement_stays_on_the_original_inode, quiesce.rs:664-681.
func TestQuiescePublishingAfterUserDirectoryReplacementStaysOnTheOriginalInode(t *testing.T) {
	root := t.TempDir()
	userData := filepath.Join(root, "user-data")
	if err := os.Mkdir(userData, 0o700); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(root, "moved-user-data")
	lease := quiesceAcquire(t, userData)

	if err := os.Rename(userData, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(userData, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := lease.Publish(); err != nil {
		t.Fatal(err)
	}

	if !quiesceExists(filepath.Join(moved, LeaseName)) {
		t.Fatal("the lease left the directory it was acquired in")
	}
	if quiesceExists(filepath.Join(userData, LeaseName)) {
		t.Fatal("the lease was published in the replacement directory")
	}
	lease.Release()
	if quiesceExists(filepath.Join(moved, LeaseName)) {
		t.Fatal("the lease outlived its release")
	}
}

// dropping_after_user_directory_replacement_does_not_remove_the_replacement_lease, quiesce.rs:683-700.
func TestQuiesceDroppingAfterUserDirectoryReplacementDoesNotRemoveTheReplacementLease(t *testing.T) {
	root := t.TempDir()
	userData := filepath.Join(root, "user-data")
	if err := os.Mkdir(userData, 0o700); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(root, "moved-user-data")
	lease := quiesceAcquire(t, userData)
	written := lease.written

	if err := os.Rename(userData, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(userData, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userData, LeaseName), []byte(written), 0o600); err != nil {
		t.Fatal(err)
	}
	lease.Release()

	if quiesceExists(filepath.Join(moved, LeaseName)) {
		t.Fatal("the lease in the original directory was left behind")
	}
	if !quiesceExists(filepath.Join(userData, LeaseName)) {
		t.Fatal("the release removed the replacement directory's lease")
	}
}

// The hosts refuse a lease that is a hard link or a symbolic link (DictionaryQuiesceLease.h:56-61), whatever it says.
func TestQuiesceLiveRefusesLinkedLeases(t *testing.T) {
	now := time.Now()
	contents := []byte(strconv.FormatInt(now.UnixMilli()+10_000, 10) + "\n")
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "lease")
	if err := os.WriteFile(outsideFile, contents, 0o600); err != nil {
		t.Fatal(err)
	}

	hardLinked := t.TempDir()
	if err := os.Link(outsideFile, filepath.Join(hardLinked, LeaseName)); err != nil {
		t.Fatal(err)
	}
	if Live(hardLinked, now) {
		t.Fatal("a hard-linked lease is live")
	}

	symlinked := t.TempDir()
	if err := pathtrusttest.UntrustedSymlink(outsideFile, filepath.Join(symlinked, LeaseName)); err != nil {
		t.Fatal(err)
	}
	if Live(symlinked, now) {
		t.Fatal("a symbolically linked lease is live")
	}

	plain := t.TempDir()
	if err := os.WriteFile(filepath.Join(plain, LeaseName), contents, 0o600); err != nil {
		t.Fatal(err)
	}
	if !Live(plain, now) {
		t.Fatalf("the same lease %q as a plain file is not live", contents)
	}
}
