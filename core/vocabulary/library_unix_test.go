//go:build unix

package vocabulary

import (
	"os"
	"path/filepath"
	"testing"

	"msime/core/base/pathtrust/pathtrusttest"
)

// Ported from rejects_symlinked_library_storage_and_book and rejects_a_hard_linked_book_outside_the_library in crates/client-services/src/vocabulary/library.rs.

func TestVocabularyRejectsSymlinkedLibraryStorageAndBook(t *testing.T) {
	target := t.TempDir()
	linkedRoot := filepath.Join(t.TempDir(), "user-data")
	if err := pathtrusttest.UntrustedSymlink(target, linkedRoot); err != nil {
		t.Fatal(err)
	}
	linked := NewLibrary(linkedRoot)
	_, err := linked.List()
	vocabularyExpectKind(t, err, ErrorIO)
	_, _, err = linked.ExportPersonal()
	vocabularyExpectKind(t, err, ErrorIO)
	if _, err := os.Lstat(filepath.Join(target, libraryDirectory)); !os.IsNotExist(err) {
		t.Fatalf("the library was created through the link: %v", err)
	}

	library := vocabularyLibrary(t)
	vocabularyStore(t, library, Wordbook{ID: "user-1", Name: "甲", Entries: vocabularyEntries("a")}, Wordbook{ID: PersonalID, Name: PersonalName, Entries: vocabularyEntries("b")})
	for _, id := range []string{"user-1", PersonalID} {
		book := filepath.Join(library.Directory(), id+".json")
		outside := filepath.Join(t.TempDir(), "book.json")
		data, err := os.ReadFile(book)
		if err != nil {
			t.Fatal(err)
		}
		vocabularyWriteFile(t, outside, data)
		if err := os.Remove(book); err != nil {
			t.Fatal(err)
		}
		if err := pathtrusttest.UntrustedSymlink(outside, book); err != nil {
			t.Fatal(err)
		}
	}
	_, _, err = library.Load("user-1")
	vocabularyExpectKind(t, err, ErrorInvalidWordbook)
	_, _, err = library.ExportPersonal()
	vocabularyExpectKind(t, err, ErrorInvalidWordbook)
	if ids := vocabularyListedIDs(t, library); len(ids) != 0 {
		t.Fatalf("linked books were listed: %q", ids)
	}
	if _, ok := ReadPublishedPersonal(filepath.Join(library.Directory(), PersonalID+".json")); ok {
		t.Fatal("a published wordbook was read through a symbolic link")
	}
}

func TestVocabularyRejectsAHardLinkedBookOutsideTheLibrary(t *testing.T) {
	library := vocabularyLibrary(t)
	vocabularyStore(t, library, Wordbook{ID: "user-1", Name: "甲", Entries: vocabularyEntries("a")})
	book := filepath.Join(library.Directory(), "user-1.json")
	outside := filepath.Join(t.TempDir(), "book.json")
	data, err := os.ReadFile(book)
	if err != nil {
		t.Fatal(err)
	}
	vocabularyWriteFile(t, outside, data)
	if err := os.Remove(book); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(outside, book); err != nil {
		t.Fatal(err)
	}
	if err := pathtrusttest.OpenToOtherUsers(library.Directory()); err != nil {
		t.Fatal(err)
	}
	_, _, err = library.Load("user-1")
	vocabularyExpectKind(t, err, ErrorInvalidWordbook)
}
