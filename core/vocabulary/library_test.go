package vocabulary

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"msime/core/base/filelock"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

// Ported from the read and export tests of crates/client-services/src/vocabulary/library.rs and personal.rs. The Rust tests build their libraries with the writers, which stay in Rust; here the same files are written as those writers write them (serde_json::to_vec of the book, then of the index, library.rs:401-427 and 504-523).

func vocabularyEntries(words ...string) []Entry {
	entries := make([]Entry, len(words))
	for i, word := range words {
		entries[i] = Entry{Word: word, Meaning: "adj. 合成释义"}
	}
	return entries
}

func vocabularyPersonal(word, meaning string) Entry {
	return Entry{Word: word, Meaning: meaning}
}

func vocabularyLibrary(t *testing.T) *Library {
	t.Helper()
	return NewLibrary(t.TempDir())
}

func vocabularyWriteFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func vocabularyMarshal(t *testing.T, value any) []byte {
	t.Helper()
	data, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// vocabularyStore writes books and an index listing them in the given order, as a sequence of Rust imports and personal-wordbook writes leaves them.
func vocabularyStore(t *testing.T, library *Library, books ...Wordbook) {
	t.Helper()
	var index libraryIndex
	for _, book := range books {
		vocabularyWriteFile(t, filepath.Join(library.Directory(), book.ID+".json"), vocabularyMarshal(t, book))
		index.Books = append(index.Books, Summary{ID: book.ID, Name: book.Name, Total: uint(len(book.Entries)), Personal: book.ID == PersonalID})
	}
	vocabularyWriteFile(t, filepath.Join(library.Directory(), libraryIndexName), vocabularyMarshal(t, index))
}

func vocabularyListedIDs(t *testing.T, library *Library) []string {
	t.Helper()
	books, err := library.List()
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(books))
	for i, book := range books {
		ids[i] = book.ID
	}
	return ids
}

func vocabularyExpectKind(t *testing.T, err error, want ErrorKind) {
	t.Helper()
	if got := ErrorKindOf(err); got != want {
		t.Fatalf("error %v has kind %d; want %d", err, got, want)
	}
}

func TestVocabularyAnEmptyLibraryListsNothing(t *testing.T) {
	library := vocabularyLibrary(t)
	if ids := vocabularyListedIDs(t, library); len(ids) != 0 {
		t.Fatalf("listed %q", ids)
	}
	if _, ok, err := library.Load("user-1"); ok || err != nil {
		t.Fatalf("Load = %v, %v", ok, err)
	}
	// Reading creates the directory and the lock file and nothing else, as the Rust lock does.
	names, err := os.ReadDir(library.Directory())
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0].Name() != libraryLockName {
		t.Fatalf("the library directory holds %v", names)
	}
}

func TestVocabularyImportAndRemoveBookAreAtomicLibraryOperations(t *testing.T) {
	library := vocabularyLibrary(t)
	book, err := library.Import("合成词书", vocabularyEntries("alpha", "beta"), "user-synthetic")
	if err != nil || book.ID != "user-synthetic" {
		t.Fatalf("Import = %+v, err=%v", book, err)
	}
	loaded, ok, err := library.Load("user-synthetic")
	if err != nil || !ok || loaded.Name != "合成词书" {
		t.Fatalf("Load = %+v, %v, %v", loaded, ok, err)
	}
	if err := library.Remove("user-synthetic"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := library.Load("user-synthetic"); err != nil || ok {
		t.Fatalf("Load after Remove = %v, %v", ok, err)
	}
}

func TestVocabularyAStoredBookIsListedAndCanBeReadBack(t *testing.T) {
	library := vocabularyLibrary(t)
	book := Wordbook{ID: "user-1", Name: "我的词表", Entries: vocabularyEntries("alpha", "beta")}
	vocabularyStore(t, library, book)
	books, err := library.List()
	if err != nil {
		t.Fatal(err)
	}
	if want := []Summary{{ID: "user-1", Name: "我的词表", Total: 2}}; !reflect.DeepEqual(books, want) {
		t.Fatalf("List = %+v; want %+v", books, want)
	}
	loaded, ok, err := library.Load("user-1")
	if err != nil || !ok || !reflect.DeepEqual(loaded, book) {
		t.Fatalf("Load = %+v, %v, %v", loaded, ok, err)
	}
}

func TestVocabularyDueCountIncludesDueAndAllowedNewCards(t *testing.T) {
	root := t.TempDir()
	library := NewLibrary(root)
	book := Wordbook{ID: "user-1", Name: "合成词书", Entries: vocabularyEntries("alpha", "beta", "gamma")}
	vocabularyStore(t, library, book)
	progress := []byte(`{"cards":{"user-1":{"alpha":{"intervalDays":1,"easePermille":2500,"due":"2026-09-22","reviews":1,"lapses":0,"lastReviewed":"2026-09-21"},"beta":{"intervalDays":1,"easePermille":2500,"due":"2026-09-30","reviews":1,"lapses":0,"lastReviewed":"2026-09-21"}}},"daily":{"2026-09-23":{"answered":1,"introduced":1}},"settings":{"wordbook":"user-1","newPerDay":2,"sessionLimit":3}}`)
	if err := os.WriteFile(filepath.Join(root, vocabularyProgressFile), progress, 0o600); err != nil {
		t.Fatal(err)
	}
	count, err := VocabularyDueCount(root, root, "", "2026-09-23")
	if err != nil || count != 2 {
		t.Fatalf("due count = %d, err=%v", count, err)
	}
}

func TestVocabularyDueCountReadsBundledBookAndReturnsZeroWithoutProgress(t *testing.T) {
	root := t.TempDir()
	resources := filepath.Join(root, "resources")
	if err := os.MkdirAll(filepath.Join(resources, "wordbooks"), 0o700); err != nil {
		t.Fatal(err)
	}
	book := Wordbook{ID: "cet4", Name: "CET-4", Entries: vocabularyEntries("alpha")}
	if err := os.WriteFile(filepath.Join(resources, "wordbooks", "cet4.json"), vocabularyMarshal(t, book), 0o600); err != nil {
		t.Fatal(err)
	}
	count, err := VocabularyDueCount(root, resources, "", "2026-09-23")
	if err != nil || count != 0 {
		t.Fatalf("missing progress = %d, err=%v", count, err)
	}
}

func TestVocabularySeveralBooksKeepTheirImportOrder(t *testing.T) {
	library := vocabularyLibrary(t)
	vocabularyStore(t, library,
		Wordbook{ID: "user-1", Name: "甲", Entries: vocabularyEntries("a")},
		Wordbook{ID: "user-2", Name: "乙", Entries: vocabularyEntries("b")},
		Wordbook{ID: "user-3", Name: "丙", Entries: vocabularyEntries("c")},
	)
	if ids := vocabularyListedIDs(t, library); !slices.Equal(ids, []string{"user-1", "user-2", "user-3"}) {
		t.Fatalf("listed %q", ids)
	}
}

func TestVocabularyAnIndexRowWhoseFileIsGoneIsDroppedFromTheListing(t *testing.T) {
	library := vocabularyLibrary(t)
	vocabularyStore(t, library,
		Wordbook{ID: "user-1", Name: "甲", Entries: vocabularyEntries("a")},
		Wordbook{ID: "user-2", Name: "乙", Entries: vocabularyEntries("b")},
	)
	if err := os.Remove(filepath.Join(library.Directory(), "user-1.json")); err != nil {
		t.Fatal(err)
	}
	// A picker row that fails to open is worse than a row that is not there.
	if ids := vocabularyListedIDs(t, library); !slices.Equal(ids, []string{"user-2"}) {
		t.Fatalf("listed %q", ids)
	}
	if _, ok, err := library.Load("user-1"); ok || err != nil {
		t.Fatalf("Load of the removed book = %v, %v", ok, err)
	}
}

func TestVocabularyADamagedBookIsReportedRatherThanSilentlySkipped(t *testing.T) {
	library := vocabularyLibrary(t)
	vocabularyStore(t, library, Wordbook{ID: "user-1", Name: "甲", Entries: vocabularyEntries("a")})
	vocabularyWriteFile(t, filepath.Join(library.Directory(), "user-1.json"), []byte(`{"id":"user-1"}`))
	// The user imported it; it must not vanish from the picker with no explanation. serde_json fails on the missing name, so the Rust error is Json, not InvalidWordbook.
	_, _, err := library.Load("user-1")
	vocabularyExpectKind(t, err, ErrorJSON)
}

func TestVocabularyDocumentsDecodeAsSerdeJSONDecodesThem(t *testing.T) {
	library := vocabularyLibrary(t)
	path := filepath.Join(library.Directory(), "user-1.json")
	for _, document := range []struct {
		data string
		kind ErrorKind
	}{
		{`not json`, ErrorJSON},
		{`{"id":"user-1","name":"甲"}`, ErrorJSON},
		{`{"id":"user-1","name":null,"entries":[{"word":"a","meaning":"义"}]}`, ErrorJSON},
		{`{"id":"user-1","name":"甲","entries":[{"word":"a"}]}`, ErrorJSON},
		{`{"id":"user-1","name":"甲","entries":[{"word":"a","phonetic":null,"meaning":"义"}]}`, ErrorJSON},
		{`{"id":"user-1","name":"甲","entries":[{"word":"a","meaning":"义"}],"name":"乙"}`, ErrorJSON},
		{`{"id":"user-1","name":"甲","entries":[]}`, ErrorInvalidWordbook},
		{`{"id":"user-1","name":"甲","entries":[{"word":"a","meaning":"义"},{"word":"a","meaning":"义"}]}`, ErrorInvalidWordbook},
	} {
		vocabularyWriteFile(t, path, []byte(document.data))
		_, _, err := library.Load("user-1")
		if got := ErrorKindOf(err); got != document.kind {
			t.Fatalf("%s: error %v has kind %d; want %d", document.data, err, got, document.kind)
		}
	}
	// A missing phonetic is the serde default, and a member the struct does not declare is skipped.
	vocabularyWriteFile(t, path, []byte(`{"id":"user-1","name":"甲","entries":[{"word":"a","meaning":"义","extra":[1]}],"version":2}`))
	book, ok, err := library.Load("user-1")
	if err != nil || !ok || !reflect.DeepEqual(book.Entries, []Entry{{Word: "a", Meaning: "义"}}) {
		t.Fatalf("Load = %+v, %v, %v", book, ok, err)
	}
}

func TestVocabularyAnOversizedBookIsRejectedBeforeLoading(t *testing.T) {
	library := vocabularyLibrary(t)
	path := filepath.Join(library.Directory(), "user-1.json")
	vocabularyWriteFile(t, path, nil)
	// Sparse: the size is what is checked, before anything is read.
	if err := os.Truncate(path, MaxBookBytes+1); err != nil {
		t.Fatal(err)
	}
	_, _, err := library.Load("user-1")
	vocabularyExpectKind(t, err, ErrorInvalidWordbook)
}

func TestVocabularyABookWhoseStoredIDDisagreesWithItsFileIsRefused(t *testing.T) {
	library := vocabularyLibrary(t)
	book := Wordbook{ID: "user-2", Name: "错位", Entries: vocabularyEntries("a")}
	vocabularyWriteFile(t, filepath.Join(library.Directory(), "user-1.json"), vocabularyMarshal(t, book))
	_, _, err := library.Load("user-1")
	vocabularyExpectKind(t, err, ErrorInvalidWordbook)
}

func TestVocabularyAMalformedIDIsRefusedBeforeTheLibraryIsTouched(t *testing.T) {
	library := vocabularyLibrary(t)
	_, _, err := library.Load("User 1")
	vocabularyExpectKind(t, err, ErrorInvalidWordbook)
	if _, err := os.Lstat(library.Directory()); !os.IsNotExist(err) {
		t.Fatalf("the library directory exists after a refused load: %v", err)
	}
}

func TestVocabularyRejectsMalformedIndexSummaries(t *testing.T) {
	library := vocabularyLibrary(t)
	vocabularyStore(t, library, Wordbook{ID: "user-1", Name: "甲", Entries: vocabularyEntries("a")})
	vocabularyWriteFile(t, filepath.Join(library.Directory(), libraryIndexName), []byte(`{"books":[{"id":"user-1","name":"","total":20001,"builtin":false}]}`))
	_, err := library.List()
	vocabularyExpectKind(t, err, ErrorInvalidWordbook)
}

func TestVocabularyAnIndexThatMarksTheWrongBookPersonalIsRefused(t *testing.T) {
	library := vocabularyLibrary(t)
	vocabularyStore(t, library, Wordbook{ID: "user-1", Name: "甲", Entries: vocabularyEntries("a")})
	vocabularyWriteFile(t, filepath.Join(library.Directory(), libraryIndexName), []byte(`{"books":[{"id":"user-1","name":"a","total":1,"builtin":false,"personal":true}]}`))
	_, err := library.List()
	vocabularyExpectKind(t, err, ErrorInvalidWordbook)
}

func TestVocabularyIndexBoundsAreTheRustOnes(t *testing.T) {
	library := vocabularyLibrary(t)
	index := filepath.Join(library.Directory(), libraryIndexName)
	books := make([]Wordbook, 0, maxBooks+1)
	books = append(books, Wordbook{ID: PersonalID, Name: PersonalName, Entries: vocabularyEntries("w")})
	for i := range maxBooks {
		books = append(books, Wordbook{ID: "user-" + string(rune('a'+i%26)) + string(rune('a'+i/26)), Name: "书", Entries: vocabularyEntries("a")})
	}
	// The personal wordbook does not take an imported book's place: 32 imported books and it list as 33.
	vocabularyStore(t, library, books...)
	if ids := vocabularyListedIDs(t, library); len(ids) != maxBooks+1 || ids[0] != PersonalID {
		t.Fatalf("listed %q", ids)
	}
	for _, document := range []string{
		`{"books":[{"id":"personal","name":"生词本","total":5001,"builtin":false,"personal":true}]}`,
		`{"books":[{"id":"personal","name":"生词本","total":1,"builtin":false}]}`,
		`{"books":[{"id":"user-1","name":"甲","total":0,"builtin":false}]}`,
		`{"books":[{"id":"user-1","name":"甲","total":1}]}`,
		`{"books":null}`,
	} {
		vocabularyWriteFile(t, index, []byte(document))
		if _, err := library.List(); err == nil {
			t.Fatalf("%s was accepted", document)
		}
	}
	vocabularyWriteFile(t, index, []byte(`{}`))
	if ids := vocabularyListedIDs(t, library); len(ids) != 0 {
		t.Fatalf("an index without books listed %q", ids)
	}
	vocabularyWriteFile(t, index, make([]byte, maxIndexBytes+1))
	_, err := library.List()
	vocabularyExpectKind(t, err, ErrorInvalidWordbook)
}

func TestVocabularyAnExportIsTheImporterFormat(t *testing.T) {
	library := vocabularyLibrary(t)
	vocabularyStore(t, library, Wordbook{ID: PersonalID, Name: PersonalName, Entries: []Entry{
		{Word: "interview", Phonetic: "/ˈɪntəvjuː/", Meaning: "面试；面谈"},
		vocabularyPersonal("#hashtag", "话题标签"),
		vocabularyPersonal(`say "hi"`, "打招呼, 问好"),
		vocabularyPersonal("rock,paper", "石头剪刀"),
		vocabularyPersonal("tab", " 前后有空格 "),
	}})
	got, ok, err := library.ExportPersonal()
	if err != nil || !ok {
		t.Fatalf("ExportPersonal = %v, %v", ok, err)
	}
	want := "# 水杉输入法生词本：词,读音,释义\n" +
		"interview,/ˈɪntəvjuː/,面试；面谈\n" +
		"\"#hashtag\",,话题标签\n" +
		"\"say \"\"hi\"\"\",,\"打招呼, 问好\"\n" +
		"\"rock,paper\",,石头剪刀\n" +
		"tab,,\" 前后有空格 \"\n"
	if got != want {
		t.Fatalf("ExportPersonal =\n%s\nwant\n%s", got, want)
	}
	if text, ok, err := ExportPersonal(filepath.Dir(library.Directory())); err != nil || !ok || text != want {
		t.Fatalf("ExportPersonal(directory) = %q, %v, %v", text, ok, err)
	}
}

func TestVocabularyThereIsNoExportWithoutAPersonalWordbook(t *testing.T) {
	library := vocabularyLibrary(t)
	if text, ok, err := library.ExportPersonal(); ok || err != nil || text != "" {
		t.Fatalf("ExportPersonal of an empty library = %q, %v, %v", text, ok, err)
	}
	// Imported books are not the personal wordbook.
	vocabularyStore(t, library, Wordbook{ID: "user-1", Name: "甲", Entries: vocabularyEntries("a")})
	if _, ok, err := library.ExportPersonal(); ok || err != nil {
		t.Fatalf("ExportPersonal without a personal wordbook = %v, %v", ok, err)
	}
	// A damaged personal wordbook is an error, not an absent one.
	vocabularyWriteFile(t, filepath.Join(library.Directory(), PersonalID+".json"), []byte(`{"id":"personal","name":"生词本","entries":[]}`))
	_, _, err := library.ExportPersonal()
	vocabularyExpectKind(t, err, ErrorInvalidWordbook)
}

func TestVocabularyReadingWaitsForTheLibraryLock(t *testing.T) {
	library := vocabularyLibrary(t)
	vocabularyStore(t, library, Wordbook{ID: PersonalID, Name: PersonalName, Entries: []Entry{vocabularyPersonal("interview", "面试")}})
	// A second open of wordbooks.lock, as another process (a Rust writer) holds it.
	file, err := storage.OpenPrivateLockFile(filepath.Join(library.Directory(), libraryLockName))
	if err != nil {
		t.Fatal(err)
	}
	held, err := filelock.Exclusive(file)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := library.ExportPersonal()
		done <- err
	}()
	select {
	case err := <-done:
		held.Release()
		t.Fatalf("ExportPersonal finished while the lock was held: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// And a finished read releases the lock again.
	file, err = storage.OpenPrivateLockFile(filepath.Join(library.Directory(), libraryLockName))
	if err != nil {
		t.Fatal(err)
	}
	again, err := filelock.TryExclusive(file)
	if err != nil || again == nil {
		t.Fatalf("the lock is still held after the read: %v", err)
	}
	again.Release()
}

func TestVocabularyAPublishedPersonalWordbookIsReadOnlyWhenValid(t *testing.T) {
	shared := t.TempDir()
	book := Wordbook{ID: PersonalID, Name: PersonalName, Entries: []Entry{vocabularyPersonal("interview", "面试"), vocabularyPersonal("apple", "苹果")}}
	published := filepath.Join(shared, "first.json")
	vocabularyWriteFile(t, published, vocabularyMarshal(t, book))
	if got, ok := ReadPublishedPersonal(published); !ok || !reflect.DeepEqual(got, book) {
		t.Fatalf("ReadPublishedPersonal = %+v, %v", got, ok)
	}
	// 上一版读不懂或不在时当作没有。
	garbage := filepath.Join(shared, "garbage.json")
	for _, data := range []string{"not json", "{}", `{"id":"user-1","name":"甲","entries":[{"word":"a","meaning":"义"}]}`} {
		vocabularyWriteFile(t, garbage, []byte(data))
		if _, ok := ReadPublishedPersonal(garbage); ok {
			t.Fatalf("%s was read as a personal wordbook", data)
		}
	}
	if _, ok := ReadPublishedPersonal(filepath.Join(shared, "none")); ok {
		t.Fatal("a missing file was read")
	}
	oversized := filepath.Join(shared, "oversized.json")
	vocabularyWriteFile(t, oversized, nil)
	if err := os.Truncate(oversized, MaxBookBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, ok := ReadPublishedPersonal(oversized); ok {
		t.Fatal("an oversized file was read")
	}
}
