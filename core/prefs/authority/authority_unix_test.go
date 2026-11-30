//go:build unix

package authority

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"msime/core/base/pathtrust/pathtrusttest"
)

func TestAuthorityRefusesLinkedLockDocumentAndDirectory(t *testing.T) {
	// rust: preferences/reporting_authority.rs::reporting_authority_refuses_linked_lock_document_and_directory
	root := t.TempDir()
	source := authorityNewTestSource(filepath.Join(root, "source"))
	authority := New(filepath.Join(root, "authority"))
	if _, err := authority.PublishFrom(source, true, "policy"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{authorityLockName, authorityDocumentName} {
		path := filepath.Join(authority.Directory(), name)
		saved := authorityReadFile(t, path)
		outside := filepath.Join(root, "outside-"+name)
		authorityWriteFile(t, outside, saved)
		authorityRemove(t, path)
		if err := pathtrusttest.UntrustedSymlink(outside, path); err != nil {
			t.Fatal(err)
		}
		if _, err := authorityCurrent(authority); err == nil {
			t.Fatalf("read through a linked %s", name)
		}
		if _, err := authority.PublishFrom(source, true, "policy"); err == nil {
			t.Fatalf("published through a linked %s", name)
		}
		if got := authorityReadFile(t, outside); !bytes.Equal(got, saved) {
			t.Fatalf("the target of the linked %s changed: %q", name, got)
		}
		authorityRemove(t, path)
		authorityWriteFile(t, path, saved)
	}
	linked := filepath.Join(root, "linked-authority")
	if err := pathtrusttest.UntrustedSymlink(authority.Directory(), linked); err != nil {
		t.Fatal(err)
	}
	if _, err := authorityCurrent(New(linked)); err == nil {
		t.Fatal("read through a linked directory")
	}
}

func TestAuthorityReadsRealReadonlyFilesWithoutCreatingAnything(t *testing.T) {
	// rust: preferences/reporting_authority.rs::reporting_authority_reads_real_readonly_files_without_creating_anything
	root := t.TempDir()
	source := authorityNewTestSource(filepath.Join(root, "source"))
	authority := New(filepath.Join(root, "authority"))
	first := authorityEnabledOf(t)(authority.PublishFrom(source, true, "policy"))
	for _, name := range []string{authorityLockName, authorityDocumentName} {
		if err := os.Chmod(filepath.Join(authority.Directory(), name), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(authority.Directory(), 0o500); err != nil {
		t.Fatal(err)
	}
	result, err := authorityCurrent(authority)
	if err := os.Chmod(authority.Directory(), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := authorityEnabledOf(t)(result, err); got != first {
		t.Fatalf("read %+v, want %+v", got, first)
	}
	entries, err := os.ReadDir(authority.Directory())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	slices.Sort(names)
	if want := []string{authorityDocumentName, authorityLockName}; !slices.Equal(names, want) {
		t.Fatalf("entries %q, want %q", names, want)
	}
}
