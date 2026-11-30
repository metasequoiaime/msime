// Package vocabulary 提供词书、复习状态和词库服务。
package vocabulary

import (
	"msime/core/base/text"
	"msime/core/vocabulary/bookdata"
)

// 词条格式由插件导入和词书服务共用，旧包名保留类型别名以维持调用方接口。
const (
	MaxWordChars     = bookdata.MaxWordChars
	MaxPhoneticChars = bookdata.MaxPhoneticChars
	MaxMeaningChars  = bookdata.MaxMeaningChars
	MaxIDChars       = bookdata.MaxIDChars
	MaxNameChars     = bookdata.MaxNameChars
	MaxEntries       = bookdata.MaxEntries
)

type Entry = bookdata.Entry

func wordIsValid(value string) bool { return bookdata.WordIsValid(value) }
func IDIsWellFormed(id string) bool { return bookdata.IDIsWellFormed(id) }

// Wordbook is a loaded word list. The field order and names are the Rust struct's, so sjson writes it as serde_json does.
type Wordbook struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Entries []Entry `json:"entries"`
}

// IsValid reports whether the book is one this code could have produced.
//
// Duplicate headwords are rejected rather than deduplicated. A card is keyed by its word, so two rows spelling the same word are one card with two glosses, and silently keeping whichever came last would make the book's own contents depend on row order.
func (b *Wordbook) IsValid() bool {
	if !IDIsWellFormed(b.ID) ||
		b.Name == "" ||
		!text.IsBoundedChars(b.Name, MaxNameChars) ||
		len(b.Entries) == 0 ||
		len(b.Entries) > MaxEntries {
		return false
	}
	for _, entry := range b.Entries {
		if !entry.IsValid() {
			return false
		}
	}
	seen := make(map[string]struct{}, len(b.Entries))
	for _, entry := range b.Entries {
		if _, repeated := seen[entry.Word]; repeated {
			return false
		}
		seen[entry.Word] = struct{}{}
	}
	return true
}

// Words returns the headwords, in the order the book lists them.
//
// Order is the book's own, never sorted here. A 考研 list is ordered by the compiler's idea of what to learn first, and re-sorting it alphabetically would throw that away.
func (b *Wordbook) Words() []string {
	words := make([]string, len(b.Entries))
	for i, entry := range b.Entries {
		words[i] = entry.Word
	}
	return words
}

// Entry returns the entry for word, and whether the book has one.
func (b *Wordbook) Entry(word string) (Entry, bool) {
	for _, entry := range b.Entries {
		if entry.Word == word {
			return entry, true
		}
	}
	return Entry{}, false
}
