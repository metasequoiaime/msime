// Package history is the Go port of crates/client-core/src/clipboard.rs and clipboard/categories.rs: the bounded, persisted clipboard history the desktop and mobile hosts share, and the category catalog beside it. Hosts decide which system clipboard events to observe; this package only stores what they hand over.
//
// The file contract is shared with today's writers (shared/contracts/persisted-state/inventory.json entries clipboard-history-desktop, clipboard-history-mobile and clipboard-categories): the history is written as serde_json::to_vec writes [ClipboardHistoryEntry], byte for byte, through package sjson; it is read in that form and in the plain array of strings the Windows Server and the Linux C++ tools write; every writer holds the exclusive lock on the sidecar <history>.lock, which is never removed; files are replaced through package storage (0600 files, 0700 directories, temporary file then rename).
//
// Grapheme clusters are counted with github.com/rivo/uniseg, which implements Unicode 15.0.0, where the Rust code uses unicode-segmentation 1.13.3 (Unicode 17.0.0). The two count differently for text the later rules join, most visibly Indic conjuncts (rule GB9c, Unicode 15.1): see graphemes_test.go.
package history

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/go-json-experiment/json/jsontext"
	"github.com/rivo/uniseg"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

// Limits are the history capacities a user can choose (CLIPBOARD_HISTORY_LIMITS).
var Limits = [5]int{50, 100, 200, 500, 1000}

const (
	// DefaultLimit is the capacity of a new installation or of preferences without one (DEFAULT_CLIPBOARD_HISTORY_LIMIT).
	DefaultLimit = 50
	// MaxEntries is the absolute capacity of the shared store; hosts open it with the capacity their preferences choose.
	MaxEntries = 1000
	// maxInputEntries bounds the decoder before deduplication and the visible-entry limit. The plain string arrays the Windows Server writes may contain duplicates, so this is larger than MaxEntries while still rejecting an unbounded array of tiny strings.
	maxInputEntries = MaxEntries * 100
	// MaxTextUTF16Units is the Windows history's length of one desktop entry in UTF-16 code units.
	MaxTextUTF16Units = 4000
	// MaxTextBytes is the UTF-8 size of a desktop entry of MaxTextUTF16Units units.
	MaxTextBytes = MaxTextUTF16Units * 3
	// MaxMobileTextCharacters is the number of grapheme clusters a mobile entry may hold.
	MaxMobileTextCharacters = 10_000
	// MaxMobileTextBytes is the UTF-8 size a mobile entry may hold; MaxMobileTextCharacters bounds its characters.
	MaxMobileTextBytes = 100_000
	// maxHistoryBytes is the largest history document read: JSON may escape every input byte as six ASCII bytes, and structured records add a small, bounded amount of metadata around every string.
	maxHistoryBytes = uint64(MaxEntries*(MaxMobileTextBytes*6+128) + 2)
)

var (
	// ErrInvalidData is the kind of the errors for a history or category document that is too large or does not decode (io::ErrorKind::InvalidData).
	ErrInvalidData = errors.New("invalid data")
	// ErrInvalidInput is the kind of the errors for a path or an argument the store refuses (io::ErrorKind::InvalidInput).
	ErrInvalidInput = errors.New("invalid input")
)

// kindError carries the Rust io::Error's message and its kind, which errors.Is finds.
type kindError struct {
	kind    error
	message string
}

func (e *kindError) Error() string { return e.message }
func (e *kindError) Unwrap() error { return e.kind }

func invalidData(message string) error  { return &kindError{ErrInvalidData, message} }
func invalidInput(message string) error { return &kindError{ErrInvalidInput, message} }

// NormalizeText matches the Windows history length without splitting a Unicode character: trailing NULs and carriage returns go, and the text is cut after MaxTextUTF16Units UTF-16 code units.
func NormalizeText(text string) string {
	text = strings.TrimRight(text, "\x00\r")
	units := 0
	for index, character := range text {
		units += utf16.RuneLen(character)
		if units > MaxTextUTF16Units {
			return text[:index]
		}
	}
	return text
}

// Entry is one history record, ClipboardHistoryEntry in Rust. The JSON form is the Rust one: camelCase names, categoryId only when set, unknown members rejected.
type Entry struct {
	Text        string  `json:"text"`
	TimestampMs uint64  `json:"timestampMs"`
	Pinned      bool    `json:"pinned"`
	CategoryID  *string `json:"categoryId,omitzero"`
}

// storedEntry reads an Entry. The required members are pointers so that a missing one fails as it does in Rust, where only categoryId has a default.
type storedEntry struct {
	Text        *string `json:"text"`
	TimestampMs *uint64 `json:"timestampMs"`
	Pinned      *bool   `json:"pinned"`
	CategoryID  *string `json:"categoryId"`
	_           sjson.DenyUnknownFields
}

// decodeHistory reads the untagged StoredHistory: structured entries first, then the legacy plain array of strings.
func decodeHistory(data []byte) ([]Entry, error) {
	var structured []storedEntry
	if sjson.Unmarshal(data, &structured) == nil {
		entries := make([]Entry, 0, len(structured))
		complete := true
		for _, value := range structured {
			if value.Text == nil || value.TimestampMs == nil || value.Pinned == nil {
				complete = false
				break
			}
			entries = append(entries, Entry{Text: *value.Text, TimestampMs: *value.TimestampMs, Pinned: *value.Pinned, CategoryID: value.CategoryID})
		}
		if complete {
			return entries, nil
		}
	}
	var legacy []string
	if sjson.Unmarshal(data, &legacy) != nil {
		return nil, invalidData("invalid clipboard history document")
	}
	// Preserve the legacy newest-first order with deterministic timestamps. The next successful mutation upgrades the file.
	length := uint64(len(legacy))
	entries := make([]Entry, 0, len(legacy))
	for index, text := range legacy {
		timestamp := uint64(0)
		if uint64(index) < length {
			timestamp = length - uint64(index)
		}
		entries = append(entries, Entry{Text: NormalizeText(text), TimestampMs: timestamp})
	}
	return entries, nil
}

// ReplaceOutcome is the result of Store.Replace.
type ReplaceOutcome int

const (
	// Replaced means the entry's text changed; its timestamp and pin did not.
	Replaced ReplaceOutcome = iota
	// Merged means the new text equals another entry's; the two became one at the edited entry's position.
	Merged
	// Unchanged means the new text equals the old one; nothing was written.
	Unchanged
	// NotFound means the entry is gone (another host removed or cleared it); nothing was written.
	NotFound
	// Invalid means the new text is not acceptable (blank, too long or containing NUL); the disk was not touched.
	Invalid
)

func (o ReplaceOutcome) String() string {
	switch o {
	case Replaced:
		return "Replaced"
	case Merged:
		return "Merged"
	case Unchanged:
		return "Unchanged"
	case NotFound:
		return "NotFound"
	case Invalid:
		return "Invalid"
	}
	return "ReplaceOutcome(" + strconv.Itoa(int(o)) + ")"
}

// Store is ClipboardHistoryStore: a history file, the capacity this host uses for it and the entries it last saw. Every mutation reloads the file under the writer lock, so a stale Store never loses another writer's records. A Store is not safe for concurrent use; separate Stores on one path are.
type Store struct {
	path    string
	limit   int
	entries []Entry
	// now is the wall clock in milliseconds since the Unix epoch; tests replace it.
	now func() uint64
}

// Open opens the history at path with DefaultLimit.
func Open(path string) *Store {
	return OpenWithLimit(path, DefaultLimit)
}

// OpenWithLimit opens the history at path with limit, or with DefaultLimit when limit is not one of Limits. Nothing is read before Load or a mutation.
func OpenWithLimit(path string, limit int) *Store {
	return &Store{path: path, limit: normalizeLimit(limit), now: wallClockMillis}
}

// Limit is the capacity this Store keeps.
func (s *Store) Limit() int { return s.limit }

// SetLimit changes the capacity, falling back to DefaultLimit for a value not in Limits.
func (s *Store) SetLimit(limit int) { s.limit = normalizeLimit(limit) }

// Entries are the entries as last loaded or written, pinned first and then newest first. The caller must not modify them.
func (s *Store) Entries() []Entry { return s.entries }

// parent is the history's directory, or "" for a bare file name, as Rust's path.parent() filtered to non-empty.
func (s *Store) parent() string {
	parent, ok := pathtrust.Parent(s.path)
	if !ok {
		return ""
	}
	return parent
}

func (s *Store) parentOrDot() string {
	if parent := s.parent(); parent != "" {
		return parent
	}
	return "."
}

func (s *Store) reload() (*Store, error) {
	latest := &Store{path: s.path, limit: s.limit, now: s.now}
	if err := latest.Load(); err != nil {
		return nil, err
	}
	return latest, nil
}

// Load reads the history. A missing file is an empty history; a file that is too large, has too many items or does not decode fails with ErrInvalidData and leaves the entries as they were.
func (s *Store) Load() error {
	if parent := s.parent(); parent != "" {
		if err := storage.RejectSymlink(parent); err != nil {
			return err
		}
	}
	if err := storage.RejectSymlink(s.path); err != nil {
		return err
	}
	categories, err := s.Categories()
	if err != nil {
		return err
	}
	file, err := storage.OpenPrivateFileIn(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		s.entries = nil
		return nil
	}
	if err != nil {
		return err
	}
	data, err := boundedio.ReadBoundedFile(file, maxHistoryBytes, func() error {
		return invalidData("clipboard history exceeds size limit")
	})
	file.Close()
	if err != nil {
		return err
	}
	if err := validateItemCount(data); err != nil {
		return err
	}
	values, err := decodeHistory(data)
	if err != nil {
		return err
	}
	values = slices.DeleteFunc(values, func(value Entry) bool { return !validStored(value.Text) })
	for index := range values {
		retainCategory(&values[index], categories)
	}
	sortEntries(values)
	var entries []Entry
	for _, value := range values {
		if slices.ContainsFunc(entries, func(entry Entry) bool { return entry.Text == value.Text }) {
			continue
		}
		if entries == nil {
			entries = make([]Entry, 0, s.limit)
		}
		entries = append(entries, value)
		if len(entries) == s.limit {
			break
		}
	}
	s.entries = entries
	return nil
}

// ExportText is a snapshot for reading: every entry's full text in history order, unchanged, and nothing written.
func (s *Store) ExportText() string {
	var text strings.Builder
	fmt.Fprintf(&text, "水杉剪贴板历史，共 %d 条\n", len(s.entries))
	for index, entry := range s.entries {
		pinned := ""
		if entry.Pinned {
			pinned = " · 已置顶"
		}
		fmt.Fprintf(&text, "\n========== %d%s ==========\n", index+1, pinned)
		text.WriteString(entry.Text)
		text.WriteByte('\n')
	}
	return text.String()
}

// Push records desktop text, normalized to the Windows history length. It reports false without writing when the text is not acceptable or the history is full of pinned entries.
func (s *Store) Push(text string) (bool, error) {
	text = NormalizeText(text)
	if !valid(text) {
		return false, nil
	}
	return s.pushValidated(text)
}

// PushMobile records mobile text unchanged within Apple's character and UTF-8 limits; desktop capture uses Push.
func (s *Store) PushMobile(text string) (bool, error) {
	if !MobileTextIsValid(text) {
		return false, nil
	}
	return s.pushValidated(text)
}

func (s *Store) pushValidated(text string) (bool, error) {
	lock, err := s.lockWriter()
	if err != nil {
		return false, err
	}
	defer lock.Release()
	latest, err := s.reload()
	if err != nil {
		return false, err
	}
	next := latest.entries
	timestamp := s.nextTimestamp(next)
	if index := slices.IndexFunc(next, func(item Entry) bool { return item.Text == text }); index >= 0 {
		entry := next[index]
		next = slices.Delete(next, index, index+1)
		entry.TimestampMs = timestamp
		next = append(next, entry)
	} else {
		if len(next) == s.limit {
			index := lastUnpinned(next)
			if index < 0 {
				s.entries = next
				return false, nil
			}
			next = slices.Delete(next, index, index+1)
		}
		next = append(next, Entry{Text: text, TimestampMs: timestamp})
	}
	sortEntries(next)
	if err := s.persist(next); err != nil {
		return false, err
	}
	s.entries = next
	return true, nil
}

// Clear removes the history file under the writer lock; the lock sidecar and the category catalog stay.
func (s *Store) Clear() error {
	return s.clearWith(func() {})
}

func (s *Store) clearWith(beforeRemove func()) error {
	lock, err := s.lockWriter()
	if err != nil {
		return err
	}
	defer lock.Release()
	beforeRemove()
	if err := storage.RemovePrivateFile(s.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	s.entries = nil
	return nil
}

// Remove deletes the entry with text, found by content rather than by a stale host's row index.
func (s *Store) Remove(text string) (bool, error) {
	lock, err := s.lockWriter()
	if err != nil {
		return false, err
	}
	defer lock.Release()
	latest, err := s.reload()
	if err != nil {
		return false, err
	}
	oldLength := len(latest.entries)
	latest.entries = slices.DeleteFunc(latest.entries, func(entry Entry) bool { return entry.Text == text })
	removed := oldLength != len(latest.entries)
	if removed {
		if err := s.persist(latest.entries); err != nil {
			return false, err
		}
	}
	s.entries = latest.entries
	return removed, nil
}

// RemoveMany deletes every entry whose text is in texts in one write and returns the removed entries, complete, for a short-lived undo.
func (s *Store) RemoveMany(texts []string) ([]Entry, error) {
	lock, err := s.lockWriter()
	if err != nil {
		return nil, err
	}
	defer lock.Release()
	latest, err := s.reload()
	if err != nil {
		return nil, err
	}
	var removed []Entry
	for _, entry := range latest.entries {
		if slices.Contains(texts, entry.Text) {
			removed = append(removed, entry)
		}
	}
	if len(removed) > 0 {
		latest.entries = slices.DeleteFunc(latest.entries, func(entry Entry) bool { return slices.Contains(texts, entry.Text) })
		if err := s.persist(latest.entries); err != nil {
			return nil, err
		}
	}
	s.entries = latest.entries
	return removed, nil
}

// RestoreMany puts complete entries back in one write. An entry whose text is already present is not overwritten, so an undo never drops what the user added since.
func (s *Store) RestoreMany(entries []Entry) error {
	for _, entry := range entries {
		if !MobileTextIsValid(entry.Text) {
			return nil
		}
	}
	lock, err := s.lockWriter()
	if err != nil {
		return err
	}
	defer lock.Release()
	latest, err := s.reload()
	if err != nil {
		return err
	}
	categories, err := latest.Categories()
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if slices.ContainsFunc(latest.entries, func(current Entry) bool { return current.Text == entry.Text }) {
			continue
		}
		entry.CategoryID = cloneString(entry.CategoryID)
		retainCategory(&entry, categories)
		latest.entries = append(latest.entries, entry)
	}
	sortEntries(latest.entries)
	for len(latest.entries) > latest.limit {
		index := lastUnpinned(latest.entries)
		if index < 0 {
			break
		}
		latest.entries = slices.Delete(latest.entries, index, index+1)
	}
	if err := s.persist(latest.entries); err != nil {
		return err
	}
	s.entries = latest.entries
	return nil
}

// SetPinned pins or unpins the entry with text, found by content so a stale host never acts on a shifted row.
func (s *Store) SetPinned(text string, pinned bool) (bool, error) {
	lock, err := s.lockWriter()
	if err != nil {
		return false, err
	}
	defer lock.Release()
	latest, err := s.reload()
	if err != nil {
		return false, err
	}
	index := slices.IndexFunc(latest.entries, func(entry Entry) bool { return entry.Text == text })
	if index < 0 {
		s.entries = latest.entries
		return false, nil
	}
	if latest.entries[index].Pinned != pinned {
		latest.entries[index].Pinned = pinned
		sortEntries(latest.entries)
		if err := s.persist(latest.entries); err != nil {
			return false, err
		}
	}
	s.entries = latest.entries
	return true, nil
}

// Replace changes the text of the entry with text to replacement, found by content rather than by the host's possibly stale row.
//
// The edited entry keeps its place: its timestamp and pin do not change, so an edit does not move it to the top. When replacement equals another entry's text the two become one at the edited entry's position, pinned if either was. replacement is checked with the mobile rules (MobileTextIsValid); when it fails the disk is not touched.
func (s *Store) Replace(text, replacement string) (ReplaceOutcome, error) {
	if !MobileTextIsValid(replacement) {
		return Invalid, nil
	}
	lock, err := s.lockWriter()
	if err != nil {
		return 0, err
	}
	defer lock.Release()
	latest, err := s.reload()
	if err != nil {
		return 0, err
	}
	next := latest.entries
	index := slices.IndexFunc(next, func(entry Entry) bool { return entry.Text == text })
	if index < 0 {
		s.entries = next
		return NotFound, nil
	}
	if text == replacement {
		s.entries = next
		return Unchanged, nil
	}
	outcome := Replaced
	if duplicate := slices.IndexFunc(next, func(entry Entry) bool { return entry.Text == replacement }); duplicate >= 0 {
		next[index].Pinned = next[index].Pinned || next[duplicate].Pinned
		next[index].Text = replacement
		next = slices.Delete(next, duplicate, duplicate+1)
		outcome = Merged
	} else {
		next[index].Text = replacement
	}
	sortEntries(next)
	if err := s.persist(next); err != nil {
		return 0, err
	}
	s.entries = next
	return outcome, nil
}

// lockWriter takes the exclusive writer lock on <history>.lock, creating the history's directory first.
func (s *Store) lockWriter() (*filelock.Scoped, error) {
	isDirectory, err := storage.CreateDirectoryAndCheck(s.parentOrDot())
	if err != nil {
		return nil, err
	}
	if !isDirectory {
		return nil, invalidInput("clipboard history parent is not a real directory")
	}
	if err := storage.RejectSymlink(s.path); err != nil {
		return nil, err
	}
	// Keep this sidecar stable across atomic replacement and clear. Removing it would let another process lock a different inode at the same path.
	file, err := storage.OpenPrivateLockFile(s.path + ".lock")
	if err != nil {
		return nil, err
	}
	return filelock.Exclusive(file)
}

// persist writes entries as serde_json::to_vec does and replaces the history file through its opened directory.
func (s *Store) persist(entries []Entry) error {
	data, err := marshalEntries(entries)
	if err != nil {
		return err
	}
	return writePrivate(s.parentOrDot(), s.path, data, "history has no name")
}

// marshalEntries is serde_json::to_vec of a slice of entries: [] for none.
func marshalEntries(entries []Entry) ([]byte, error) {
	if entries == nil {
		entries = []Entry{}
	}
	return sjson.Marshal(entries)
}

func writePrivate(parent, path string, data []byte, noName string) error {
	name, ok := pathtrust.FileName(path)
	if !ok {
		return invalidInput(noName)
	}
	directory, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.WriteFile(name, data)
}

func sortEntries(entries []Entry) {
	slices.SortStableFunc(entries, func(left, right Entry) int {
		if left.Pinned != right.Pinned {
			if left.Pinned {
				return -1
			}
			return 1
		}
		switch {
		case left.TimestampMs > right.TimestampMs:
			return -1
		case left.TimestampMs < right.TimestampMs:
			return 1
		}
		return 0
	})
}

func lastUnpinned(entries []Entry) int {
	for index := len(entries) - 1; index >= 0; index-- {
		if !entries[index].Pinned {
			return index
		}
	}
	return -1
}

func normalizeLimit(limit int) int {
	if slices.Contains(Limits[:], limit) {
		return limit
	}
	return DefaultLimit
}

func wallClockMillis() uint64 {
	milliseconds := time.Now().UnixMilli()
	if milliseconds < 0 {
		return 0
	}
	return uint64(milliseconds)
}

func (s *Store) nextTimestamp(entries []Entry) uint64 {
	newest := uint64(0)
	for _, entry := range entries {
		newest = max(newest, entry.TimestampMs)
	}
	if newest < ^uint64(0) {
		newest++
	}
	return max(newest, s.now())
}

func valid(text string) bool {
	return text != "" && len(text) <= MaxTextBytes && validCharacters(text)
}

// MobileTextIsValid is the persisted-text check of the mobile hosts, so they need not reproduce the Unicode segmentation rules: not blank, at most MaxMobileTextBytes bytes and MaxMobileTextCharacters grapheme clusters, and no NUL.
func MobileTextIsValid(text string) bool {
	return strings.TrimSpace(text) != "" && boundedStored(text)
}

func validStored(text string) bool {
	return text != "" && boundedStored(text)
}

func boundedStored(text string) bool {
	return len(text) <= MaxMobileTextBytes && validCharacters(text) && uniseg.GraphemeClusterCount(text) <= MaxMobileTextCharacters
}

// validCharacters matches the Windows history, which keeps every control character as user content; NUL is the one exception because the source stores C strings and the native bridges rely on NUL-free text. Invalid UTF-8, which no Rust caller can pass, is refused too.
func validCharacters(text string) bool {
	return !strings.Contains(text, "\x00") && utf8.ValidString(text)
}

// validateItemCount fails as the Rust count pass does: the document must be one JSON array of at most maxInputEntries items and nothing after it but whitespace. It runs before anything is decoded so an array of tiny strings cannot make the decoder allocate without bound.
func validateItemCount(data []byte) error {
	failure := invalidData("invalid clipboard history document")
	decoder := jsontext.NewDecoder(bytes.NewReader(data), jsontext.AllowDuplicateNames(true))
	token, err := decoder.ReadToken()
	if err != nil || token.Kind() != '[' {
		return failure
	}
	count := 0
	for decoder.PeekKind() != ']' {
		if err := decoder.SkipValue(); err != nil {
			return failure
		}
		count++
		if count > maxInputEntries {
			return failure
		}
	}
	if _, err := decoder.ReadToken(); err != nil {
		return failure
	}
	if _, err := decoder.ReadToken(); !errors.Is(err, io.EOF) {
		return failure
	}
	return nil
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}
