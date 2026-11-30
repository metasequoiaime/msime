package phrases

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf16"

	"msime/settings-nsgo/internal/pages/phrases/locales"
	"msime/settings-nsgo/internal/rust"
)

// Limits of client-services' common_phrases store (common_phrases.rs and categories.rs).
const (
	// MaxOwnPhrases is how many phrases the user may add themselves; phrases from community packs do not count.
	MaxOwnPhrases = 200
	// MaxPhraseUTF16 is the longest text or note, in UTF-16 units as the store counts them.
	MaxPhraseUTF16 = 1000
	// MaxCategories is how many categories there may be.
	MaxCategories = 6
	// MaxCategoryUTF16 is the longest category name.
	MaxCategoryUTF16 = 20
)

// Method is the Rust export the page reads and writes the common phrases through: {directory, action:{operation,...}} -> the whole document.
const Method = "common_phrases"

// ExpandAll and ExpandNone are the expanded_category values that open every group and none; any other value is a category id.
const (
	ExpandAll  = "all"
	ExpandNone = ""
)

// Phrase is one common phrase. Pack is "" for one the user added, else the id of the community pack it came from; Category is "" when it has none.
type Phrase struct {
	ID       string
	Text     string
	Pack     string
	Note     string
	Category string
}

// Own reports whether the user added the phrase themselves.
func (p Phrase) Own() bool { return p.Pack == "" }

// Pack is an installed community phrase pack.
type Pack struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Revision int    `json:"revision"`
}

// Category is a local phrase category.
type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Document is the whole store as every operation returns it. Skipped is only above 0 after installing a pack, the entries it did not take.
type Document struct {
	Phrases          []Phrase
	Packs            []Pack
	Skipped          int
	Categories       []Category
	ExpandedCategory string
}

// UnmarshalJSON reads the store's document: a phrase's pack and category are null or absent when it has none, the note is absent when empty and expanded_category is absent when it is "all".
func (d *Document) UnmarshalJSON(b []byte) error {
	var w struct {
		Phrases []struct {
			ID       string  `json:"id"`
			Text     string  `json:"text"`
			Pack     *string `json:"pack"`
			Note     string  `json:"note"`
			Category *string `json:"category"`
		} `json:"phrases"`
		Packs      []Pack     `json:"packs"`
		Skipped    int        `json:"skipped"`
		Categories []Category `json:"categories"`
		Expanded   *string    `json:"expanded_category"`
	}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	*d = Document{Packs: w.Packs, Skipped: w.Skipped, Categories: w.Categories, ExpandedCategory: ExpandAll}
	if w.Expanded != nil {
		d.ExpandedCategory = *w.Expanded
	}
	for _, p := range w.Phrases {
		ph := Phrase{ID: p.ID, Text: p.Text, Note: p.Note}
		if p.Pack != nil {
			ph.Pack = *p.Pack
		}
		if p.Category != nil {
			ph.Category = *p.Category
		}
		d.Phrases = append(d.Phrases, ph)
	}
	return nil
}

// OwnCount is how many phrases the user added themselves, to stop an add past the limit before asking the store.
func (d Document) OwnCount() int {
	n := 0
	for _, p := range d.Phrases {
		if p.Own() {
			n++
		}
	}
	return n
}

// CategoryName names a category id as the page shows it: 全部 for "all", the category's name, else 未分类.
func (d Document) CategoryName(m locales.Messages, id string) string {
	if id == ExpandAll {
		return m.ExpandAll()
	}
	for _, c := range d.Categories {
		if c.ID == id {
			return c.Name
		}
	}
	return m.Uncategorized()
}

// ExpandedName names the expanded category: 不展开 for none, else as CategoryName.
func (d Document) ExpandedName(m locales.Messages) string {
	if d.ExpandedCategory == ExpandNone {
		return m.ExpandNone()
	}
	return d.CategoryName(m, d.ExpandedCategory)
}

// Phrase returns the phrase id.
func (d Document) Phrase(id string) (Phrase, bool) {
	for _, p := range d.Phrases {
		if p.ID == id {
			return p, true
		}
	}
	return Phrase{}, false
}

// UTF16Len is s's length in UTF-16 units, as the store, Java and Swift count it.
func UTF16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// hasControlExceptNewline reports an ISO control character other than \n (Java's Character.isISOControl, Rust's char::is_control).
func hasControlExceptNewline(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r != '\n' && unicode.IsControl(r) })
}

// ValidText reports whether text can be saved, as client-services' valid_phrase_text decides: not all white space, 1–1000 UTF-16 units, no control character but \n. The store checks again.
func ValidText(text string) bool {
	return strings.TrimSpace(text) != "" && UTF16Len(text) <= MaxPhraseUTF16 && !hasControlExceptNewline(text)
}

// ValidNote reports whether a note can be saved: at most 1000 UTF-16 units and no control character but \n; empty clears it.
func ValidNote(note string) bool {
	return UTF16Len(note) <= MaxPhraseUTF16 && !hasControlExceptNewline(note)
}

// Failure is the sentence for a failed operation, as CommonPhrasesStore.failureMessage words the store's stable codes; an unknown code reads as the generic failure, so nothing internal reaches the user.
func Failure(m locales.Messages, code string) string {
	switch code {
	case "common_phrases_category_invalid":
		return m.FailCategoryInvalid()
	case "common_phrases_category_duplicate":
		return m.FailCategoryDuplicate()
	case "common_phrases_category_limit":
		return m.FailCategoryLimit()
	case "common_phrases_note_invalid":
		return m.FailNoteInvalid()
	case "common_phrases_invalid":
		return m.FailInvalid()
	case "common_phrases_duplicate":
		return m.FailDuplicate()
	case "common_phrases_limit":
		return m.FailLimit()
	case "common_phrases_too_large":
		return m.FailTooLarge()
	case "common_phrases_not_found":
		return m.FailNotFound()
	case "common_phrases_corrupt":
		return m.FailCorrupt()
	case CodeUnavailable:
		return m.FailUnavailable()
	}
	return m.FailGeneric()
}

// CodeUnavailable is the failure without a preferences directory: the first setup has not run.
const CodeUnavailable = "unavailable"

// Code is the store's error code in err, "" for a failure that is not the store's.
func Code(err error) string {
	var e *rust.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Caller is the part of rust.Client the store needs.
type Caller interface {
	Call(ctx context.Context, method string, params, out any) error
}

// Store performs common_phrases operations on one preferences directory.
type Store struct {
	Client    Caller
	Directory string
}

// Action is one operation's members, operation included.
type Action map[string]any

// Do performs action and returns the whole document after it.
func (s Store) Do(ctx context.Context, action Action) (Document, error) {
	if !strings.HasPrefix(s.Directory, "/") {
		return Document{}, &rust.Error{Code: CodeUnavailable}
	}
	var d Document
	err := s.Client.Call(ctx, Method, map[string]any{"directory": s.Directory, "action": action}, &d)
	return d, err
}

// The operations of client-services' CommonPhrasesAction the page uses.

func Load() Action { return Action{"operation": "load"} }

// Add adds text; a note is only sent where the page edits notes, as iOS's store never did.
func Add(text string, note *string) Action {
	a := Action{"operation": "add", "text": text}
	if note != nil {
		a["note"] = *note
	}
	return a
}

func Remove(id string) Action { return Action{"operation": "remove", "id": id} }

// Replace changes a phrase's text and, when note is not nil, its note; without one the store keeps the note it has.
func Replace(id, text string, note *string) Action {
	a := Action{"operation": "replace", "id": id, "text": text}
	if note != nil {
		a["note"] = *note
	}
	return a
}

func AddCategory(name string) Action { return Action{"operation": "add_category", "name": name} }

func RenameCategory(id, name string) Action {
	return Action{"operation": "rename_category", "id": id, "name": name}
}

func RemoveCategory(id string) Action { return Action{"operation": "remove_category", "id": id} }

// Categorize puts phrase id in category, or in none for "".
func Categorize(id, category string) Action {
	var c any
	if category != "" {
		c = category
	}
	return Action{"operation": "categorize", "id": id, "category": c}
}

func SetExpandedCategory(category string) Action {
	return Action{"operation": "set_expanded_category", "category": category}
}

// Synced reports whether action changes what cloud sync carries: the texts and their order. Categories, the expanded group and notes are local, so their operations mark nothing, as CommonPhrasesStore passes writes=false for them.
func Synced(action Action) bool {
	switch action["operation"] {
	case "add", "remove", "replace", "move", "categorize", "install_pack", "remove_pack":
		return true
	}
	return false
}
