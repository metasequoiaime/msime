package vocabulary

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMergeAndDrainPublishedPersonalKeepsChangedEntries(t *testing.T) {
	keyboard := t.TempDir()
	settings := t.TempDir()
	shared := t.TempDir()
	library := NewLibrary(keyboard)
	entry, _ := PersonalEntryFromGloss("面试", "interview", "")
	if _, err := library.AddPersonal(entry); err != nil {
		t.Fatal(err)
	}
	published := filepath.Join(shared, "published.json")
	book, _, err := library.Load(PersonalID)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeSyntheticPersonalBook(published, book); err != nil {
		t.Fatal(err)
	}
	report, err := MergePublishedPersonal(settings, published, "")
	if err != nil || report.Added != 1 {
		t.Fatalf("merge = %+v, err=%v", report, err)
	}
	if _, err := library.AddPersonal(Entry{Word: "interview", Meaning: "面谈"}); err != nil {
		t.Fatal(err)
	}
	removed, err := DrainPublishedPersonal(keyboard, published)
	if err != nil || removed != 0 {
		t.Fatalf("drain changed = %d, err=%v", removed, err)
	}
}

func writeSyntheticPersonalBook(path string, book Wordbook) error {
	data, err := json.Marshal(book)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
