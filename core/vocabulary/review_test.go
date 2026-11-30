package vocabulary

import (
	"path/filepath"
	"testing"
)

func TestVocabularyReviewLoadStartsWithEmptyStatus(t *testing.T) {
	directory := t.TempDir()
	status, err := VocabularyReviewLoad(directory, filepath.Join(directory, "resources"), "", "2026-09-23")
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Wordbooks) != 0 || status.Settings.Wordbook != "" || status.Settings.NewPerDay != 20 || status.Settings.SessionLimit != 200 || status.Due != 0 || status.AnsweredToday != 0 || len(status.Queue) != 0 {
		t.Fatalf("status = %+v", status)
	}
}

func TestVocabularyReviewLoadOrdersDueAndNewCards(t *testing.T) {
	directory := t.TempDir()
	library := NewLibrary(directory)
	book := Wordbook{ID: "user-1", Name: "合成词书", Entries: vocabularyEntries("alpha", "beta", "gamma")}
	vocabularyStore(t, library, book)
	vocabularyWriteFile(t, filepath.Join(directory, vocabularyProgressFile), []byte(`{"cards":{"user-1":{"alpha":{"intervalDays":1,"easePermille":2500,"due":"2026-09-20","reviews":1,"lapses":0,"lastReviewed":"2026-09-19"},"beta":{"intervalDays":1,"easePermille":2500,"due":"2026-09-30","reviews":1,"lapses":0,"lastReviewed":"2026-09-19"}}},"daily":{"2026-09-23":{"answered":1,"introduced":1}},"settings":{"wordbook":"user-1","newPerDay":2,"sessionLimit":3}}`))
	status, err := VocabularyReviewLoad(directory, filepath.Join(directory, "resources"), "", "2026-09-23")
	if err != nil {
		t.Fatal(err)
	}
	if status.Due != 2 || status.Introducing != 1 || status.Remaining != 0 || status.AnsweredToday != 1 || len(status.Queue) != 2 || status.Queue[0].Word != "alpha" || status.Queue[1].Word != "gamma" {
		t.Fatalf("status = %+v", status)
	}
}
