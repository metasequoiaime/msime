package vocabulary

import "testing"

func TestPersonalEntryFromGlossAndMerge(t *testing.T) {
	entry, ok := PersonalEntryFromGloss("面试", "interview; audition", "/a/\n/b/")
	if !ok || entry.Word != "interview" || entry.Phonetic != "/a/" || entry.Meaning != "面试" {
		t.Fatalf("entry = %+v, ok=%v", entry, ok)
	}
	library := NewLibrary(t.TempDir())
	outcome, err := library.AddPersonal(entry)
	if err != nil || outcome != PersonalAdded {
		t.Fatalf("first add = %v, err=%v", outcome, err)
	}
	second, _ := PersonalEntryFromGloss("面谈", "interview", "")
	outcome, err = library.AddPersonal(second)
	if err != nil || outcome != PersonalMerged {
		t.Fatalf("merge = %v, err=%v", outcome, err)
	}
	book, ok, err := library.Load(PersonalID)
	if err != nil || !ok || book.Entries[0].Meaning != "面试；面谈" {
		t.Fatalf("book = %+v, ok=%v, err=%v", book, ok, err)
	}
}
