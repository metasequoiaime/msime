package vocabulary

import "errors"

var ErrPersonalPublishedInvalid = errors.New("published personal wordbook is invalid")

// MergePublishedPersonal merges a published keyboard snapshot into the settings wordbook.
func MergePublishedPersonal(directory, published, previous string) (PersonalImportReport, error) {
	book, ok := ReadPublishedPersonal(published)
	if !ok {
		return PersonalImportReport{}, ErrPersonalPublishedInvalid
	}
	before := []Entry(nil)
	if previous != "" {
		if old, ok := ReadPublishedPersonal(previous); ok {
			before = old.Entries
		}
	}
	fresh := make([]Entry, 0, len(book.Entries))
	for _, entry := range book.Entries {
		found := false
		for _, old := range before {
			if entry == old {
				found = true
				break
			}
		}
		if !found {
			fresh = append(fresh, entry)
		}
	}
	return NewLibrary(directory).MergePersonal(fresh)
}

// DrainPublishedPersonal removes only the entries identical to a published snapshot.
func DrainPublishedPersonal(directory, published string) (int, error) {
	book, ok := ReadPublishedPersonal(published)
	if !ok {
		return 0, ErrPersonalPublishedInvalid
	}
	return NewLibrary(directory).RemovePersonalEntries(book.Entries)
}
