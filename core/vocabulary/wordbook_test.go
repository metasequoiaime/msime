package vocabulary

import (
	"slices"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

// Ported from crates/client-services/src/vocabulary/wordbook.rs tests.

func vocabularyEntry(word string) Entry {
	return Entry{Word: word, Phonetic: "/juːˈbɪkwɪtəs/", Meaning: "adj. 无处不在的"}
}

func vocabularyBook() Wordbook {
	return Wordbook{ID: "cet-4", Name: "CET-4", Entries: []Entry{vocabularyEntry("ubiquitous"), vocabularyEntry("ephemeral")}}
}

func TestVocabularyAnEntryNeedsAWordAndAMeaningWithinTheLimits(t *testing.T) {
	if !vocabularyEntry("ubiquitous").IsValid() {
		t.Fatal("an ordinary entry is valid")
	}
	// A missing transcription is ordinary in a user's own list.
	noPhonetic := vocabularyEntry("ubiquitous")
	noPhonetic.Phonetic = ""
	if !noPhonetic.IsValid() {
		t.Fatal("an entry without a transcription is valid")
	}
	noWord := vocabularyEntry("x")
	noWord.Word = ""
	noMeaning := vocabularyEntry("x")
	noMeaning.Meaning = ""
	if noWord.IsValid() || noMeaning.IsValid() {
		t.Fatal("an entry needs a word and a meaning")
	}
	if vocabularyEntry(strings.Repeat("a", MaxWordChars+1)).IsValid() {
		t.Fatal("a headword over the limit is refused")
	}
	full := vocabularyEntry("x")
	full.Meaning = strings.Repeat("词", MaxMeaningChars)
	if !full.IsValid() {
		t.Fatal("a meaning of exactly the limit is valid")
	}
	full.Meaning = strings.Repeat("词", MaxMeaningChars+1)
	if full.IsValid() {
		t.Fatal("a meaning over the limit is refused")
	}
}

func TestVocabularyAControlCharacterIsRefusedInEveryField(t *testing.T) {
	phonetic := vocabularyEntry("x")
	phonetic.Phonetic = "/ju\x00/"
	meaning := vocabularyEntry("x")
	meaning.Meaning = "adj.\n无处不在的"
	for _, entry := range []Entry{vocabularyEntry("ubiqui\ttous"), phonetic, meaning} {
		if entry.IsValid() {
			t.Fatalf("%+v is valid", entry)
		}
	}
}

func TestVocabularyAnIdentifierIsLowercaseASCIIDigitsAndInnerHyphens(t *testing.T) {
	for _, id := range []string{"cet-4", "kaoyan", "user-2026-09-23"} {
		if !IDIsWellFormed(id) {
			t.Fatalf("%q is refused", id)
		}
	}
	for _, id := range []string{"", "CET-4", "cet_4", "-cet", "cet-", "词书", strings.Repeat("a", MaxIDChars+1)} {
		if IDIsWellFormed(id) {
			t.Fatalf("%q is accepted", id)
		}
	}
}

func TestVocabularyABookIsRejectedWhenItRepeatsAHeadword(t *testing.T) {
	book := vocabularyBook()
	if !book.IsValid() {
		t.Fatal("the sample book is valid")
	}
	repeated := vocabularyBook()
	repeated.Entries = append(repeated.Entries, vocabularyEntry("ubiquitous"))
	if repeated.IsValid() {
		t.Fatal("two rows for one word are one card with two glosses, not a valid book")
	}
}

func TestVocabularyABookNeedsAnIdentifierANameAndAtLeastOneEntry(t *testing.T) {
	empty := vocabularyBook()
	empty.Entries = nil
	badID := vocabularyBook()
	badID.ID = "CET 4"
	noName := vocabularyBook()
	noName.Name = ""
	longName := vocabularyBook()
	longName.Name = strings.Repeat("名", MaxNameChars+1)
	for _, book := range []Wordbook{empty, badID, noName, longName} {
		if book.IsValid() {
			t.Fatalf("%+v is valid", book)
		}
	}
}

func TestVocabularyLookupsKeepTheBooksOwnOrder(t *testing.T) {
	book := vocabularyBook()
	if got := book.Words(); !slices.Equal(got, []string{"ubiquitous", "ephemeral"}) {
		t.Fatalf("Words = %q; a compiled list is ordered by what to learn first, never re-sort it", got)
	}
	if entry, ok := book.Entry("ephemeral"); !ok || entry.Word != "ephemeral" {
		t.Fatalf("Entry(ephemeral) = %+v, %v", entry, ok)
	}
	if _, ok := book.Entry("absent"); ok {
		t.Fatal("Entry(absent) found something")
	}
}

func TestVocabularyTheModelWritesWhatSerdeJSONWrites(t *testing.T) {
	// serde_json::to_vec of the Rust Wordbook and WordbookSummary: fields in declaration order, phonetic always written, pack and personal skipped when false.
	book := Wordbook{ID: "user-1", Name: "甲", Entries: []Entry{{Word: "a", Meaning: "adj. 合成释义"}}}
	data, err := sjson.Marshal(book)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":"user-1","name":"甲","entries":[{"word":"a","phonetic":"","meaning":"adj. 合成释义"}]}`; string(data) != want {
		t.Fatalf("book = %s; want %s", data, want)
	}
	index := libraryIndex{Books: []Summary{{ID: PersonalID, Name: PersonalName, Total: 1, Personal: true}, {ID: "user-1", Name: "甲", Total: 1}}}
	data, err = sjson.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"books":[{"id":"personal","name":"生词本","total":1,"builtin":false,"personal":true},{"id":"user-1","name":"甲","total":1,"builtin":false}]}`; string(data) != want {
		t.Fatalf("index = %s; want %s", data, want)
	}
}
