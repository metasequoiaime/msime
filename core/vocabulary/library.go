package vocabulary

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/base/text"
)

// The wordbooks available to review, on disk (library.rs).
//
// One file per book under <directory>/vocabulary-wordbooks/: a book runs to a few megabytes, and importing one must not rewrite the others. Beside them is a small index.json naming each book and its size, so listing the library does not read every book. The index is written inside the same lock as the book it describes, and List drops any entry whose file has gone: the index is a cache of the directory, never the authority on it.
//
// 生词本（PersonalID）也放在这里，是同一目录、同一把锁下的一本书，区别是它可以逐词写入。它只存在本机，不进任何同步。

const (
	// maxBooks is the most imported books one library may hold.
	maxBooks = 32
	// MaxBookBytes is the largest single book that will be read. Twenty thousand entries with a long gloss each.
	MaxBookBytes = 8 * 1024 * 1024
	// maxIndexBytes is the largest index that will be read. Thirty-two short records.
	maxIndexBytes = 64 * 1024
	// libraryDirectory is the directory, relative to the host-supplied application data directory.
	libraryDirectory = "vocabulary-wordbooks"
	// libraryLockName is the lock file inside libraryDirectory that every reader and writer takes exclusively.
	libraryLockName = "wordbooks.lock"
	// libraryIndexName is the index file inside libraryDirectory.
	libraryIndexName = "index.json"
)

// PersonalID is the fixed id of the personal wordbook (生词本). Imported books are user-…, bundled books carry their own names and plugin books are pack-…, so none collides with it.
const PersonalID = "personal"

// PersonalName is the name the personal wordbook shows in the book list.
const PersonalName = "生词本"

// MaxPersonalEntries is the most words the personal wordbook holds.
const MaxPersonalEntries = 5_000

// ErrorKind is the variant of WordbookLibraryError a failure is. Hosts map kinds to error codes (crates/settings-host/src/settings.rs wordbook_error_code), so a Go failure must have the kind the Rust code would have returned.
type ErrorKind int

const (
	// ErrorIO is WordbookLibraryError::Io: the storage itself failed.
	ErrorIO ErrorKind = iota + 1
	// ErrorJSON is WordbookLibraryError::Json: a document did not decode.
	ErrorJSON
	// ErrorInvalidWordbook is WordbookLibraryError::InvalidWordbook.
	ErrorInvalidWordbook
	// ErrorUnknownWordbook is WordbookLibraryError::UnknownWordbook.
	ErrorUnknownWordbook
	// ErrorLibraryFull is WordbookLibraryError::LibraryFull.
	ErrorLibraryFull
	// ErrorInvalidEntry is WordbookLibraryError::InvalidEntry: a word or meaning to add to the personal wordbook is not in wordbook form.
	ErrorInvalidEntry
	// ErrorPersonalFull is WordbookLibraryError::PersonalFull: the personal wordbook already holds MaxPersonalEntries words.
	ErrorPersonalFull
	// ErrorImport is WordbookLibraryError::Import: imported text had no usable row.
	ErrorImport
)

// LibraryError is WordbookLibraryError. Err is the underlying failure for ErrorIO, ErrorJSON and ErrorImport and nil otherwise.
type LibraryError struct {
	Kind ErrorKind
	Err  error
}

// Error is the Display text of the Rust error. For ErrorIO and ErrorJSON the wrapped part is the Go error's text, which is not the Rust one's.
func (e *LibraryError) Error() string {
	switch e.Kind {
	case ErrorIO:
		return fmt.Sprintf("vocabulary wordbook storage failed: %v", e.Err)
	case ErrorJSON:
		return fmt.Sprintf("invalid vocabulary wordbook document: %v", e.Err)
	case ErrorInvalidWordbook:
		return "vocabulary wordbook is invalid"
	case ErrorUnknownWordbook:
		return "vocabulary wordbook is not in the library"
	case ErrorLibraryFull:
		return "the vocabulary library is full"
	case ErrorInvalidEntry:
		return "the personal wordbook entry is invalid"
	case ErrorPersonalFull:
		return "the personal wordbook is full"
	case ErrorImport:
		return fmt.Sprint(e.Err)
	}
	return fmt.Sprintf("vocabulary wordbook error %d", int(e.Kind))
}

func (e *LibraryError) Unwrap() error {
	return e.Err
}

// ErrorKindOf is the kind of a LibraryError in err's chain, and 0 when there is none.
func ErrorKindOf(err error) ErrorKind {
	var libraryError *LibraryError
	if errors.As(err, &libraryError) {
		return libraryError.Kind
	}
	return 0
}

func ioError(err error) error {
	return &LibraryError{Kind: ErrorIO, Err: err}
}

func jsonError(err error) error {
	return &LibraryError{Kind: ErrorJSON, Err: err}
}

func invalidWordbook() error {
	return &LibraryError{Kind: ErrorInvalidWordbook}
}

// errMissingField stands for serde_json's "missing field" error, which a member absent from the input raises in Rust but which sjson leaves to the caller.
var errMissingField = errors.New("missing field")

// Summary is WordbookSummary: what the picker needs to draw one row, without reading the book itself. The field order, names and omissions are the Rust struct's, so sjson writes it as serde_json does.
type Summary struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Total uint   `json:"total"`
	// Builtin marks a bundled book, which cannot be deleted. Every book is currently imported, so it is currently always false.
	Builtin bool `json:"builtin"`
	// Pack marks a book from a wordbook plugin (id pack-<plugin id>), uninstalled on the plugin page rather than deleted here. Omitted when false, so index.json is unchanged for imported books.
	Pack bool `json:"pack,omitzero"`
	// Personal marks the personal wordbook (id PersonalID). Omitted when false.
	Personal bool `json:"personal,omitzero"`
}

// libraryIndex is LibraryIndex, the contents of index.json.
type libraryIndex struct {
	Books []Summary `json:"books"`
}

// importedCount is how many imported books the index lists, not counting the personal wordbook.
func (i *libraryIndex) importedCount() int {
	count := 0
	for _, book := range i.Books {
		if !book.Personal {
			count++
		}
	}
	return count
}

// The wire types below decode as serde_json decodes the Rust structs: a member without #[serde(default)] is required (a pointer that stays nil when it is absent, and null fails like an absent member does in Rust), and a defaulted one is a plain field that sjson leaves zero when it is absent and refuses as null.

type entryWire struct {
	Word     *string `json:"word"`
	Phonetic string  `json:"phonetic"`
	Meaning  *string `json:"meaning"`
}

type wordbookWire struct {
	ID      *string      `json:"id"`
	Name    *string      `json:"name"`
	Entries *[]entryWire `json:"entries"`
}

type summaryWire struct {
	ID       *string `json:"id"`
	Name     *string `json:"name"`
	Total    *uint   `json:"total"`
	Builtin  *bool   `json:"builtin"`
	Pack     bool    `json:"pack"`
	Personal bool    `json:"personal"`
}

type indexWire struct {
	Books []summaryWire `json:"books"`
}

// decodeWordbook is serde_json::from_slice::<Wordbook>.
func decodeWordbook(data []byte) (Wordbook, error) {
	var wire wordbookWire
	if err := sjson.Unmarshal(data, &wire); err != nil {
		return Wordbook{}, err
	}
	if wire.ID == nil || wire.Name == nil || wire.Entries == nil {
		return Wordbook{}, errMissingField
	}
	book := Wordbook{ID: *wire.ID, Name: *wire.Name, Entries: make([]Entry, len(*wire.Entries))}
	for i, entry := range *wire.Entries {
		if entry.Word == nil || entry.Meaning == nil {
			return Wordbook{}, errMissingField
		}
		book.Entries[i] = Entry{Word: *entry.Word, Phonetic: entry.Phonetic, Meaning: *entry.Meaning}
	}
	return book, nil
}

// decodeIndex is serde_json::from_slice::<LibraryIndex>.
func decodeIndex(data []byte) (libraryIndex, error) {
	var wire indexWire
	if err := sjson.Unmarshal(data, &wire); err != nil {
		return libraryIndex{}, err
	}
	index := libraryIndex{Books: make([]Summary, len(wire.Books))}
	for i, book := range wire.Books {
		if book.ID == nil || book.Name == nil || book.Total == nil || book.Builtin == nil {
			return libraryIndex{}, errMissingField
		}
		index.Books[i] = Summary{ID: *book.ID, Name: *book.Name, Total: *book.Total, Builtin: *book.Builtin, Pack: book.Pack, Personal: book.Personal}
	}
	return index, nil
}

// Library is WordbookLibrary: the wordbooks in a host-supplied directory. This port only reads; every method takes the library's exclusive lock, creating the directory and lock file when they are missing as the Rust code does.
type Library struct {
	directory string
}

// NewLibrary is WordbookLibrary::new for the host-supplied application data directory.
func NewLibrary(directory string) *Library {
	return &Library{directory: filepath.Join(directory, libraryDirectory)}
}

// Directory is the library's own directory, <directory>/vocabulary-wordbooks.
func (l *Library) Directory() string {
	return l.directory
}

// libraryLock is LibraryLock: the opened library directory and the exclusive lock on its wordbooks.lock, held for the whole of one operation.
type libraryLock struct {
	directory *storage.Directory
	lock      *filelock.Scoped
}

func (l *libraryLock) release() {
	l.directory.Close()
	l.lock.Release()
}

// lock is WordbookLibrary::lock (library.rs:259-277).
func (l *Library) lock() (*libraryLock, error) {
	if err := storage.RejectSymlink(filepath.Dir(l.directory)); err != nil {
		return nil, ioError(err)
	}
	real, err := storage.CreateDirectoryAndCheck(l.directory)
	if err != nil {
		return nil, ioError(err)
	}
	if !real {
		return nil, ioError(&fs.PathError{Op: "open", Path: l.directory, Err: errors.New("vocabulary wordbook directory is not a real directory")})
	}
	directory, err := storage.OpenPrivateDirectory(l.directory)
	if err != nil {
		return nil, ioError(err)
	}
	file, err := directory.OpenLockFile(libraryLockName)
	if err != nil {
		directory.Close()
		return nil, ioError(err)
	}
	scoped, err := filelock.Exclusive(file)
	if err != nil {
		directory.Close()
		return nil, ioError(err)
	}
	return &libraryLock{directory: directory, lock: scoped}, nil
}

// readIndexLocked is WordbookLibrary::read_index_locked (library.rs:279-309).
func (l *Library) readIndexLocked(lock *libraryLock) (libraryIndex, error) {
	file, err := lock.directory.OpenFile(libraryIndexName)
	if errors.Is(err, fs.ErrNotExist) {
		return libraryIndex{}, nil
	}
	if err != nil {
		return libraryIndex{}, invalidWordbook()
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFileWith(file, maxIndexBytes, invalidWordbook, ioError)
	if err != nil {
		return libraryIndex{}, err
	}
	index, err := decodeIndex(data)
	if err != nil {
		return libraryIndex{}, jsonError(err)
	}
	// 生词本不占导入书的名额，所以索引最多比 maxBooks 多一行。
	if len(index.Books) > maxBooks+1 || index.importedCount() > maxBooks {
		return libraryIndex{}, invalidWordbook()
	}
	for _, book := range index.Books {
		if !IDIsWellFormed(book.ID) ||
			book.Name == "" ||
			!text.IsBoundedChars(book.Name, MaxNameChars) ||
			book.Total == 0 ||
			book.Total > MaxEntries ||
			book.Personal != (book.ID == PersonalID) ||
			(book.Personal && book.Total > MaxPersonalEntries) {
			return libraryIndex{}, invalidWordbook()
		}
	}
	return index, nil
}

// List is every book the library holds, in the order they were imported (WordbookLibrary::list).
//
// An index entry whose file has gone is dropped rather than reported: the book is genuinely not there, and a picker row that fails to open is worse than a row that is absent.
func (l *Library) List() ([]Summary, error) {
	lock, err := l.lock()
	if err != nil {
		return nil, err
	}
	defer lock.release()
	index, err := l.readIndexLocked(lock)
	if err != nil {
		return nil, err
	}
	books := make([]Summary, 0, len(index.Books))
	for _, book := range index.Books {
		file, err := lock.directory.OpenFile(book.ID + ".json")
		if err != nil {
			continue
		}
		file.Close()
		books = append(books, book)
	}
	return books, nil
}

// Load is one book in full (WordbookLibrary::load); false when the library does not have it.
func (l *Library) Load(id string) (Wordbook, bool, error) {
	if !IDIsWellFormed(id) {
		return Wordbook{}, false, invalidWordbook()
	}
	lock, err := l.lock()
	if err != nil {
		return Wordbook{}, false, err
	}
	defer lock.release()
	return l.loadLocked(lock, id)
}

// NewImportedWordbookID creates the user- id used by a new imported wordbook.
func NewImportedWordbookID() (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return "user-" + hex.EncodeToString(random[:]), nil
}

// Import stores an imported book and updates the index under one exclusive lock.
func (l *Library) Import(name string, entries []Entry, id string) (Wordbook, error) {
	book := Wordbook{ID: id, Name: name, Entries: entries}
	if !book.IsValid() || id == PersonalID {
		return Wordbook{}, invalidWordbook()
	}
	lock, err := l.lock()
	if err != nil {
		return Wordbook{}, err
	}
	defer lock.release()
	index, err := l.readIndexLocked(lock)
	if err != nil {
		return Wordbook{}, err
	}
	if !slices.ContainsFunc(index.Books, func(summary Summary) bool { return summary.ID == id }) && index.importedCount() >= maxBooks {
		return Wordbook{}, &LibraryError{Kind: ErrorLibraryFull}
	}
	data, err := sjson.Marshal(book)
	if err != nil {
		return Wordbook{}, jsonError(err)
	}
	if len(data) > MaxBookBytes {
		return Wordbook{}, invalidWordbook()
	}
	if err := lock.directory.WriteFile(id+".json", data); err != nil {
		return Wordbook{}, ioError(err)
	}
	summary := Summary{ID: book.ID, Name: book.Name, Total: uint(len(book.Entries))}
	updated := false
	for i := range index.Books {
		if index.Books[i].ID == id {
			index.Books[i] = summary
			updated = true
			break
		}
	}
	if !updated {
		index.Books = append(index.Books, summary)
	}
	indexData, err := sjson.Marshal(index)
	if err != nil {
		return Wordbook{}, jsonError(err)
	}
	if err := lock.directory.WriteFile(libraryIndexName, indexData); err != nil {
		return Wordbook{}, ioError(err)
	}
	return book, nil
}

// Remove removes an imported wordbook. The caller clears its progress separately.
func (l *Library) Remove(id string) error {
	if !IDIsWellFormed(id) {
		return invalidWordbook()
	}
	lock, err := l.lock()
	if err != nil {
		return err
	}
	defer lock.release()
	index, err := l.readIndexLocked(lock)
	if err != nil {
		return err
	}
	before := len(index.Books)
	index.Books = slices.DeleteFunc(index.Books, func(book Summary) bool { return book.ID == id })
	file, fileErr := lock.directory.OpenFile(id + ".json")
	if fileErr == nil {
		_ = file.Close()
	}
	if len(index.Books) == before && fileErr != nil {
		if errors.Is(fileErr, fs.ErrNotExist) {
			return &LibraryError{Kind: ErrorUnknownWordbook}
		}
		return invalidWordbook()
	}
	indexData, err := sjson.Marshal(index)
	if err != nil {
		return jsonError(err)
	}
	if err := lock.directory.WriteFile(libraryIndexName, indexData); err != nil {
		return ioError(err)
	}
	if err := lock.directory.RemoveFile(id + ".json"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return ioError(err)
	}
	return nil
}

// RemovePersonalEntry removes one word from the personal wordbook. Removing the final word removes the book.
func (l *Library) RemovePersonalEntry(word string) (bool, error) {
	if !wordIsValid(word) {
		return false, &LibraryError{Kind: ErrorInvalidEntry}
	}
	lock, err := l.lock()
	if err != nil {
		return false, err
	}
	defer lock.release()
	book, ok, err := l.loadLocked(lock, PersonalID)
	if err != nil || !ok {
		return false, err
	}
	entries := make([]Entry, 0, len(book.Entries))
	removed := false
	for _, entry := range book.Entries {
		if entry.Word == word {
			removed = true
			continue
		}
		entries = append(entries, entry)
	}
	if !removed {
		return false, nil
	}
	return true, l.writePersonalLocked(lock, entries)
}

// MergePersonal merges valid entries into the personal wordbook and reports each outcome.
func (l *Library) MergePersonal(incoming []Entry) (PersonalImportReport, error) {
	lock, err := l.lock()
	if err != nil {
		return PersonalImportReport{}, err
	}
	defer lock.release()
	book, ok, err := l.loadLocked(lock, PersonalID)
	if err != nil {
		return PersonalImportReport{}, err
	}
	entries := []Entry{}
	if ok {
		entries = append(entries, book.Entries...)
	}
	report := PersonalImportReport{}
	changed := false
	for _, entry := range incoming {
		if !entry.IsValid() {
			report.Failed++
			continue
		}
		found := false
		for index := range entries {
			if entries[index].Word != entry.Word {
				continue
			}
			found = true
			merged := mergePersonalEntry(&entries[index], entry)
			if merged {
				report.Merged++
				changed = true
			} else {
				report.Unchanged++
			}
			break
		}
		if found {
			continue
		}
		if len(entries) >= MaxPersonalEntries {
			report.OverLimit++
			continue
		}
		entries = append(entries, entry)
		report.Added++
		changed = true
	}
	if !changed {
		return report, nil
	}
	return report, l.writePersonalLocked(lock, entries)
}

// RemovePersonalEntries removes only entries identical to the published snapshot.
func (l *Library) RemovePersonalEntries(published []Entry) (int, error) {
	lock, err := l.lock()
	if err != nil {
		return 0, err
	}
	defer lock.release()
	book, ok, err := l.loadLocked(lock, PersonalID)
	if err != nil || !ok {
		return 0, err
	}
	remaining := make([]Entry, 0, len(book.Entries))
	removed := 0
	for _, existing := range book.Entries {
		match := false
		for _, candidate := range published {
			if existing == candidate {
				match = true
				break
			}
		}
		if match {
			removed++
		} else {
			remaining = append(remaining, existing)
		}
	}
	if removed == 0 {
		return 0, nil
	}
	return removed, l.writePersonalLocked(lock, remaining)
}

func mergePersonalEntry(existing *Entry, incoming Entry) bool {
	changed := false
	if existing.Phonetic == "" && incoming.Phonetic != "" {
		existing.Phonetic = incoming.Phonetic
		changed = true
	}
	known := map[string]bool{}
	for _, part := range strings.FieldsFunc(existing.Meaning, func(r rune) bool { return r == '；' || r == ';' }) {
		known[strings.TrimSpace(part)] = true
	}
	meaning := existing.Meaning
	for _, part := range strings.FieldsFunc(incoming.Meaning, func(r rune) bool { return r == '；' || r == ';' }) {
		part = strings.TrimSpace(part)
		if part == "" || known[part] {
			continue
		}
		candidate := meaning + "；" + part
		if utf8.RuneCountInString(candidate) <= MaxMeaningChars {
			meaning = candidate
			known[part] = true
			changed = true
		}
	}
	existing.Meaning = meaning
	return changed
}

func (l *Library) writePersonalLocked(lock *libraryLock, entries []Entry) error {
	index, err := l.readIndexLocked(lock)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		index.Books = slices.DeleteFunc(index.Books, func(summary Summary) bool { return summary.ID == PersonalID })
		indexData, err := sjson.Marshal(index)
		if err != nil {
			return jsonError(err)
		}
		if err := lock.directory.WriteFile(libraryIndexName, indexData); err != nil {
			return ioError(err)
		}
		if err := lock.directory.RemoveFile(PersonalID + ".json"); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return ioError(err)
		}
		return nil
	}
	book := Wordbook{ID: PersonalID, Name: PersonalName, Entries: entries}
	if len(entries) > MaxPersonalEntries || !book.IsValid() {
		return invalidWordbook()
	}
	data, err := sjson.Marshal(book)
	if err != nil {
		return jsonError(err)
	}
	if err := lock.directory.WriteFile(PersonalID+".json", data); err != nil {
		return ioError(err)
	}
	summary := Summary{ID: PersonalID, Name: PersonalName, Total: uint(len(entries)), Personal: true}
	found := false
	for i := range index.Books {
		if index.Books[i].ID == PersonalID {
			index.Books[i] = summary
			found = true
			break
		}
	}
	if !found {
		index.Books = append([]Summary{summary}, index.Books...)
	}
	indexData, err := sjson.Marshal(index)
	if err != nil {
		return jsonError(err)
	}
	if err := lock.directory.WriteFile(libraryIndexName, indexData); err != nil {
		return ioError(err)
	}
	return nil
}

// loadLocked is WordbookLibrary::load_locked (library.rs:346-368), for a caller that holds the lock.
func (l *Library) loadLocked(lock *libraryLock, id string) (Wordbook, bool, error) {
	file, err := lock.directory.OpenFile(id + ".json")
	if errors.Is(err, fs.ErrNotExist) {
		return Wordbook{}, false, nil
	}
	if err != nil {
		return Wordbook{}, false, invalidWordbook()
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFileWith(file, MaxBookBytes, invalidWordbook, ioError)
	if err != nil {
		return Wordbook{}, false, err
	}
	book, err := decodeWordbook(data)
	if err != nil {
		return Wordbook{}, false, jsonError(err)
	}
	// A book that does not validate is reported, never silently skipped: the user imported it and would otherwise see it vanish from the picker with no explanation.
	if !book.IsValid() || book.ID != id {
		return Wordbook{}, false, invalidWordbook()
	}
	return book, true, nil
}

// ExportPersonal is the text the personal wordbook exports to (WordbookLibrary::export_personal, and personal::export for the settings page's 「导出生词本」); false when there is no personal wordbook yet.
func (l *Library) ExportPersonal() (string, bool, error) {
	lock, err := l.lock()
	if err != nil {
		return "", false, err
	}
	defer lock.release()
	book, ok, err := l.loadLocked(lock, PersonalID)
	if err != nil || !ok {
		return "", false, err
	}
	return exportPersonalText(&book), true, nil
}

// ExportPersonal is personal::export: the exported text of the personal wordbook under the application data directory directory.
func ExportPersonal(directory string) (string, bool, error) {
	return NewLibrary(directory).ExportPersonal()
}

// exportPersonalText is export_personal_text (library.rs:197-220): one word per line in three columns 词,读音,释义, the format the wordbook importer reads, so an export imports back into the personal wordbook and also as an ordinary book.
func exportPersonalText(book *Wordbook) string {
	var out strings.Builder
	out.Grow(32 + len(book.Entries)*32)
	out.WriteString("# 水杉输入法生词本：词,读音,释义\n")
	for _, entry := range book.Entries {
		writeExportField(&out, entry.Word)
		out.WriteByte(',')
		writeExportField(&out, entry.Phonetic)
		out.WriteByte(',')
		writeExportField(&out, entry.Meaning)
		out.WriteByte('\n')
	}
	return out.String()
}

// writeExportField quotes a field that holds a comma or a quote, starts with `#` (which the importer reads as a comment line) or has surrounding whitespace, doubling the quotes inside it.
func writeExportField(out *strings.Builder, value string) {
	// strings.TrimSpace trims exactly the Unicode White_Space set Rust's str::trim trims.
	if strings.ContainsAny(value, ",\"") || strings.HasPrefix(value, "#") || strings.TrimSpace(value) != value {
		out.WriteByte('"')
		out.WriteString(strings.ReplaceAll(value, "\"", "\"\""))
		out.WriteByte('"')
		return
	}
	out.WriteString(value)
}

// ReadPublishedPersonal is personal::read_published (personal.rs:78-86): the personal wordbook a keyboard published, or the previous version the settings app kept. False when the file is missing, unreadable, larger than MaxBookBytes or not a valid personal wordbook. A symbolic link is not followed.
func ReadPublishedPersonal(path string) (Wordbook, bool) {
	file, err := storage.OpenPrivateFile(path)
	if err != nil {
		return Wordbook{}, false
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFile(file, MaxBookBytes, func() error { return boundedio.ErrExceededLimit })
	if err != nil {
		return Wordbook{}, false
	}
	book, err := decodeWordbook(data)
	if err != nil || book.ID != PersonalID || !book.IsValid() {
		return Wordbook{}, false
	}
	return book, true
}
