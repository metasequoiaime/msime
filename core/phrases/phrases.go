// Package phrases 保存设置页和键盘宿主共享的无编码常用语。
package phrases

import (
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"unicode"

	"uuid"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/base/text"
)

const (
	FileName               = "CommonPhrases.json"
	MaxOwnPhrases          = 200
	MaxPhraseUTF16         = 1000
	MaxPacks               = 16
	MaxPackPhrases         = 200
	MaxFileBytes           = 2 * 1024 * 1024
	MaxCategories          = 6
	MaxCategoryUTF16       = 20
	MaxResourcePhraseUTF16 = 2000
	MaxResourcePhrases     = 200
	MaxResourceGroupChars  = 32
)

var (
	ErrIO                = errors.New("common phrases storage failed")
	ErrCorrupt           = errors.New("common phrases file is malformed; it was left unchanged")
	ErrInvalid           = errors.New("common phrase is invalid")
	ErrInvalidNote       = errors.New("common phrase note is invalid")
	ErrDuplicate         = errors.New("common phrase already exists in the same source")
	ErrLimit             = errors.New("common phrase limit reached")
	ErrTooLarge          = errors.New("common phrases file would exceed its size limit")
	ErrNotFound          = errors.New("common phrase or pack was not found")
	ErrCategoryInvalid   = errors.New("common phrase category name is invalid")
	ErrCategoryDuplicate = errors.New("common phrase category already exists")
	ErrCategoryLimit     = errors.New("common phrase category limit reached")
)

// Phrase is one saved phrase. A nil Pack means that the user owns it.
type Phrase struct {
	_        sjson.DenyUnknownFields
	ID       uuid.UUID  `json:"id"`
	Text     string     `json:"text"`
	Note     string     `json:"note,omitzero"`
	Category *uuid.UUID `json:"category,omitzero"`
	Pack     *uuid.UUID `json:"pack"`
}

type Pack struct {
	_        sjson.DenyUnknownFields
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Revision uint32    `json:"revision"`
}

type Category struct {
	_    sjson.DenyUnknownFields
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type CategoryBackup struct {
	_     sjson.DenyUnknownFields
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Texts []string  `json:"texts"`
}

type Document struct {
	_                sjson.DenyUnknownFields
	Phrases          []Phrase   `json:"phrases"`
	Packs            []Pack     `json:"packs"`
	Categories       []Category `json:"categories,omitzero"`
	ExpandedCategory string     `json:"expanded_category,omitzero"`
}

type Outcome struct {
	Document
	Skipped int `json:"skipped,omitzero"`
}

type documentJSON struct {
	Phrases          []Phrase   `json:"phrases"`
	Packs            []Pack     `json:"packs"`
	Categories       []Category `json:"categories,omitzero"`
	ExpandedCategory *string    `json:"expanded_category,omitzero"`
}

func (d Document) MarshalJSON() ([]byte, error) {
	expanded := d.ExpandedCategory
	var expandedValue *string
	if expanded != "all" {
		expandedValue = &expanded
	}
	return sjson.Marshal(documentJSON{Phrases: d.Phrases, Packs: d.Packs, Categories: d.Categories, ExpandedCategory: expandedValue})
}

type outcomeJSON struct {
	Phrases          []Phrase   `json:"phrases"`
	Packs            []Pack     `json:"packs"`
	Categories       []Category `json:"categories,omitzero"`
	ExpandedCategory *string    `json:"expanded_category,omitzero"`
	Skipped          int        `json:"skipped,omitzero"`
}

func (o Outcome) MarshalJSON() ([]byte, error) {
	expanded := o.ExpandedCategory
	var expandedValue *string
	if expanded != "all" {
		expandedValue = &expanded
	}
	return sjson.Marshal(outcomeJSON{Phrases: o.Phrases, Packs: o.Packs, Categories: o.Categories, ExpandedCategory: expandedValue, Skipped: o.Skipped})
}

func (d *Document) normalize() {
	if d.Phrases == nil {
		d.Phrases = []Phrase{}
	}
	if d.Packs == nil {
		d.Packs = []Pack{}
	}
	if d.Categories == nil {
		d.Categories = []Category{}
	}
}

// SharedPhrase 是社区短语资源中的一条正文。
type SharedPhrase struct {
	_     sjson.DenyUnknownFields
	Text  string `json:"text"`
	Group string `json:"group,omitzero"`
}

// Resource 是 install_pack 接受的社区资源 JSON 形状。
// 资源会跨 Rust/Go ABI，因此连同元数据一起校验。
type Resource struct {
	_             sjson.DenyUnknownFields
	ID            uuid.UUID       `json:"id"`
	Kind          string          `json:"kind"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Author        string          `json:"author"`
	Content       ResourceContent `json:"content"`
	Revision      uint32          `json:"revision"`
	Saves         uint64          `json:"saves"`
	Saved         bool            `json:"saved"`
	Owned         bool            `json:"owned"`
	RatingCount   uint64          `json:"rating_count"`
	RatingAverage float64         `json:"rating_average"`
	MyRating      uint8           `json:"my_rating"`
}

type ResourceContent struct {
	_       sjson.DenyUnknownFields
	Entries []any          `json:"entries,omitzero"`
	Prompt  *string        `json:"prompt,omitzero"`
	Phrases []SharedPhrase `json:"phrases,omitzero"`
}

type Store struct{ path string }

func Open(directory string) *Store {
	return &Store{path: pathtrust.Join(directory, FileName)}
}

func (s *Store) Load() (Document, error) {
	lock, err := s.lock()
	if err != nil {
		return Document{}, err
	}
	defer lock.close()
	return s.readLocked(lock)
}

func (s *Store) Add(textValue, note string) (Document, error) {
	if !ValidNote(note) {
		return Document{}, ErrInvalidNote
	}
	if !ValidText(textValue) {
		return Document{}, ErrInvalid
	}
	return s.update(func(document *Document) error {
		own := 0
		for _, phrase := range document.Phrases {
			if phrase.Pack == nil {
				own++
				if phrase.Text == textValue {
					return ErrDuplicate
				}
			}
		}
		if own >= MaxOwnPhrases {
			return ErrLimit
		}
		id := uuid.New()
		document.Phrases = append(document.Phrases, Phrase{ID: id, Text: textValue, Note: normalizeNote(note)})
		return nil
	})
}

func (s *Store) Remove(id uuid.UUID) (Document, error) {
	return s.update(func(document *Document) error {
		index, ok := phraseIndex(document, id)
		if !ok {
			return ErrNotFound
		}
		document.Phrases = slices.Delete(document.Phrases, index, index+1)
		return nil
	})
}

func (s *Store) Replace(id uuid.UUID, textValue string, note *string) (Document, error) {
	if note != nil && !ValidNote(*note) {
		return Document{}, ErrInvalidNote
	}
	if !ValidText(textValue) {
		return Document{}, ErrInvalid
	}
	return s.update(func(document *Document) error {
		index, ok := phraseIndex(document, id)
		if !ok {
			return ErrNotFound
		}
		pack := document.Phrases[index].Pack
		for _, phrase := range document.Phrases {
			if phrase.ID != id && samePack(phrase.Pack, pack) && phrase.Text == textValue {
				return ErrDuplicate
			}
		}
		document.Phrases[index].Text = textValue
		if note != nil {
			document.Phrases[index].Note = normalizeNote(*note)
		}
		return nil
	})
}

func (s *Store) Move(id uuid.UUID, index int) (Document, error) {
	return s.update(func(document *Document) error {
		if index < 0 {
			return ErrInvalid
		}
		from, ok := phraseIndex(document, id)
		if !ok {
			return ErrNotFound
		}
		if index >= len(document.Phrases) {
			return ErrInvalid
		}
		phrase := document.Phrases[from]
		document.Phrases = slices.Delete(document.Phrases, from, from+1)
		document.Phrases = slices.Insert(document.Phrases, index, phrase)
		return nil
	})
}

func (s *Store) AddCategory(name string) (Document, error) {
	name = strings.TrimSpace(name)
	return s.update(func(document *Document) error {
		if err := checkCategoryName(document, nil, name); err != nil {
			return err
		}
		if len(document.Categories) >= MaxCategories {
			return ErrCategoryLimit
		}
		document.Categories = append(document.Categories, Category{ID: uuid.New(), Name: name})
		return nil
	})
}

func (s *Store) RenameCategory(id uuid.UUID, name string) (Document, error) {
	name = strings.TrimSpace(name)
	return s.update(func(document *Document) error {
		if err := checkCategoryName(document, &id, name); err != nil {
			return err
		}
		for index := range document.Categories {
			if document.Categories[index].ID == id {
				document.Categories[index].Name = name
				return nil
			}
		}
		return ErrNotFound
	})
}

func (s *Store) RemoveCategory(id uuid.UUID) (Document, error) {
	return s.update(func(document *Document) error {
		index := slices.IndexFunc(document.Categories, func(category Category) bool { return category.ID == id })
		if index < 0 {
			return ErrNotFound
		}
		document.Categories = slices.Delete(document.Categories, index, index+1)
		for index := range document.Phrases {
			if document.Phrases[index].Category != nil && *document.Phrases[index].Category == id {
				document.Phrases[index].Category = nil
			}
		}
		if document.ExpandedCategory == id.String() {
			document.ExpandedCategory = "all"
		}
		return nil
	})
}

func (s *Store) Categorize(id uuid.UUID, category *uuid.UUID) (Document, error) {
	return s.update(func(document *Document) error {
		if category != nil && !slices.ContainsFunc(document.Categories, func(item Category) bool { return item.ID == *category }) {
			return ErrNotFound
		}
		index, ok := phraseIndex(document, id)
		if !ok {
			return ErrNotFound
		}
		document.Phrases[index].Category = cloneUUID(category)
		return nil
	})
}

func (s *Store) SetExpandedCategory(category string) (Document, error) {
	return s.update(func(document *Document) error {
		if category != "" && category != "all" && !slices.ContainsFunc(document.Categories, func(item Category) bool { return item.ID.String() == category }) {
			return ErrNotFound
		}
		document.ExpandedCategory = category
		return nil
	})
}

// InstallPack 安装或替换社区短语包，并返回因本地限制跳过的条数。
func (s *Store) InstallPack(resource Resource) (Outcome, error) {
	if !validResource(resource) {
		return Outcome{}, ErrInvalid
	}
	normalized := make([]string, 0, len(resource.Content.Phrases))
	skipped := 0
	seen := make(map[string]bool, len(resource.Content.Phrases))
	for _, phrase := range resource.Content.Phrases {
		value := normalizeLineBreaks(phrase.Text)
		if !ValidText(value) {
			skipped++
			continue
		}
		if seen[value] || len(normalized) >= MaxPackPhrases {
			skipped++
			continue
		}
		seen[value] = true
		normalized = append(normalized, value)
	}
	if len(normalized) == 0 {
		return Outcome{}, ErrInvalid
	}
	document, err := s.update(func(document *Document) error {
		pack := Pack{ID: resource.ID, Name: resource.Name, Revision: resource.Revision}
		packIndex := slices.IndexFunc(document.Packs, func(item Pack) bool { return item.ID == pack.ID })
		insertAt := len(document.Phrases)
		if packIndex >= 0 {
			document.Packs[packIndex] = pack
			first := slices.IndexFunc(document.Phrases, func(item Phrase) bool { return item.Pack != nil && *item.Pack == pack.ID })
			if first >= 0 {
				insertAt = first
			}
			document.Phrases = slices.DeleteFunc(document.Phrases, func(item Phrase) bool { return item.Pack != nil && *item.Pack == pack.ID })
		} else {
			if len(document.Packs) >= MaxPacks {
				return ErrLimit
			}
			document.Packs = append(document.Packs, pack)
		}
		entries := make([]Phrase, len(normalized))
		for index, value := range normalized {
			packID := resource.ID
			entries[index] = Phrase{ID: uuid.New(), Text: value, Pack: &packID}
		}
		document.Phrases = slices.Insert(document.Phrases, insertAt, entries...)
		return nil
	})
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{Document: document, Skipped: skipped}, nil
}

func (s *Store) RemovePack(id uuid.UUID) (Document, error) {
	return s.update(func(document *Document) error {
		index := slices.IndexFunc(document.Packs, func(item Pack) bool { return item.ID == id })
		if index < 0 {
			return ErrNotFound
		}
		document.Packs = slices.Delete(document.Packs, index, index+1)
		document.Phrases = slices.DeleteFunc(document.Phrases, func(item Phrase) bool { return item.Pack != nil && *item.Pack == id })
		return nil
	})
}

func (s *Store) ImportCategories(categories []CategoryBackup, expanded string, phraseIDs []uuid.UUID) (Document, error) {
	if len(categories) > MaxCategories {
		return Document{}, ErrCategoryLimit
	}
	return s.update(func(document *Document) error {
		adoptDefault := len(document.Categories) == 0
		mapped := make(map[uuid.UUID]uuid.UUID, len(categories))
		names := make(map[string]bool, len(categories))
		texts := make(map[string]bool)
		for _, backup := range categories {
			if backup.ID == uuid.Nil() || !ValidCategoryName(backup.Name) {
				return ErrCategoryInvalid
			}
			if _, ok := mapped[backup.ID]; ok || names[backup.Name] {
				return ErrCategoryDuplicate
			}
			names[backup.Name] = true
			categoryID := uuid.Nil()
			for _, existing := range document.Categories {
				if existing.Name == backup.Name {
					categoryID = existing.ID
					break
				}
			}
			if categoryID == uuid.Nil() {
				if len(document.Categories) >= MaxCategories {
					return ErrCategoryLimit
				}
				categoryID = uuid.New()
				document.Categories = append(document.Categories, Category{ID: categoryID, Name: backup.Name})
			}
			mapped[backup.ID] = categoryID
			for _, value := range backup.Texts {
				if !ValidText(value) || texts[value] {
					return ErrInvalid
				}
				texts[value] = true
				for index := range document.Phrases {
					if document.Phrases[index].Pack == nil && document.Phrases[index].Text == value && slices.Contains(phraseIDs, document.Phrases[index].ID) {
						document.Phrases[index].Category = cloneUUID(&categoryID)
					}
				}
			}
		}
		if expanded != "all" && expanded != "" {
			id, err := uuid.Parse(expanded)
			if err != nil {
				return ErrCategoryInvalid
			}
			mappedID, ok := mapped[id]
			if !ok {
				return ErrCategoryInvalid
			}
			expanded = mappedID.String()
		}
		if adoptDefault {
			document.ExpandedCategory = expanded
		}
		return nil
	})
}

func ValidText(value string) bool {
	return ValidTextWithLimit(value, MaxPhraseUTF16)
}

func ValidTextWithLimit(value string, maximum int) bool {
	return strings.TrimSpace(value) != "" && text.IsBoundedUTF16(value, maximum) && !text.HasDisallowedControlWithAllowed(value, []rune{'\n'})
}

func ValidNote(value string) bool {
	return text.IsBoundedUTF16(value, MaxPhraseUTF16) && !text.HasDisallowedControlWithAllowed(value, []rune{'\n'})
}

func ValidCategoryName(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && text.IsBoundedUTF16(value, MaxCategoryUTF16) && !strings.ContainsFunc(value, unicode.IsControl) && !slices.Contains([]string{"全部", "未分类", "不展开"}, value)
}

func validResource(resource Resource) bool {
	if resource.ID == uuid.Nil() || resource.Kind != "phrase" || resource.Revision == 0 || !validResourceName(resource.Name) || !validResourceName(resource.Author) || descriptionInvalid(resource.Description) || resource.Content.Prompt != nil || len(resource.Content.Entries) != 0 || len(resource.Content.Phrases) < 1 || len(resource.Content.Phrases) > MaxResourcePhrases {
		return false
	}
	for _, phrase := range resource.Content.Phrases {
		if !validResourcePhrase(phrase.Text) || !validResourceGroup(phrase.Group) {
			return false
		}
	}
	return resource.RatingCount <= 9007199254740991 && resource.MyRating <= 5 && resource.RatingAverage >= 0 && resource.RatingAverage <= 5 && resource.RatingAverage == resource.RatingAverage && (resource.RatingCount != 0 || resource.RatingAverage == 0)
}

func descriptionInvalid(value string) bool {
	return utf8RuneCount(value) > 280 || text.HasDisallowedControlWithAllowed(value, []rune{'\n', '\t'}) || strings.TrimSpace(value) != value
}

func utf8RuneCount(value string) int { return len([]rune(value)) }

func validResourceName(value string) bool {
	return text.IsBoundedChars(value, 32) && value != "" && strings.TrimSpace(value) == value
}

func validResourceGroup(value string) bool {
	return text.IsBoundedChars(value, MaxResourceGroupChars) && strings.TrimSpace(value) == value
}

func validResourcePhrase(value string) bool {
	return strings.TrimSpace(value) != "" && text.IsBoundedUTF16(value, MaxResourcePhraseUTF16) && !text.HasDisallowedControlWithAllowed(value, []rune{'\n', '\r'})
}

func normalizeLineBreaks(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
}

func normalizeNote(value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	return value
}

func (s *Store) update(change func(*Document) error) (Document, error) {
	lock, err := s.lock()
	if err != nil {
		return Document{}, err
	}
	defer lock.close()
	document, err := s.readLocked(lock)
	if err != nil {
		return Document{}, err
	}
	if err := change(&document); err != nil {
		return Document{}, err
	}
	document.normalize()
	if err := validate(&document); err != nil {
		return Document{}, ErrInvalid
	}
	if err := s.writeLocked(lock, document); err != nil {
		return Document{}, err
	}
	return document, nil
}

type phraseLock struct {
	directory *storage.Directory
	lock      *filelock.Scoped
}

func (l *phraseLock) close() {
	_ = l.lock.Release()
	_ = l.directory.Close()
}

func (s *Store) lock() (*phraseLock, error) {
	parent, ok := pathtrust.Parent(s.path)
	if !ok || parent == "" {
		parent = "."
	}
	isDirectory, err := storage.CreateDirectoryAndCheck(parent)
	if err != nil {
		return nil, err
	}
	if !isDirectory {
		return nil, ErrInvalid
	}
	directory, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		return nil, err
	}
	name, ok := pathtrust.FileName(s.path)
	if !ok {
		directory.Close()
		return nil, ErrInvalid
	}
	lockFile, err := directory.OpenLockFile(name + ".lock")
	if err != nil {
		directory.Close()
		return nil, err
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		directory.Close()
		return nil, err
	}
	return &phraseLock{directory: directory, lock: lock}, nil
}

func (s *Store) readLocked(lock *phraseLock) (Document, error) {
	name, ok := pathtrust.FileName(s.path)
	if !ok {
		return Document{}, ErrInvalid
	}
	file, err := lock.directory.OpenFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		document := Document{Phrases: []Phrase{}, Packs: []Pack{}, Categories: []Category{}, ExpandedCategory: "all"}
		return document, nil
	}
	if err != nil {
		return Document{}, ErrCorrupt
	}
	data, err := boundedio.ReadBoundedFile(file, MaxFileBytes, func() error { return ErrCorrupt })
	file.Close()
	if err != nil {
		return Document{}, ErrCorrupt
	}
	var document Document
	if sjson.Unmarshal(data, &document) != nil {
		return Document{}, ErrCorrupt
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return Document{}, ErrCorrupt
	}
	if _, present := fields["expanded_category"]; !present {
		document.ExpandedCategory = "all"
	}
	document.normalize()
	if err := validate(&document); err != nil {
		return Document{}, ErrCorrupt
	}
	return document, nil
}

func (s *Store) writeLocked(lock *phraseLock, document Document) error {
	data, err := sjson.Marshal(document)
	if err != nil {
		return ErrInvalid
	}
	if len(data) > MaxFileBytes {
		return ErrTooLarge
	}
	name, ok := pathtrust.FileName(s.path)
	if !ok {
		return ErrInvalid
	}
	if err := lock.directory.WriteFile(name, data); err != nil {
		return ErrIO
	}
	return nil
}

func validate(document *Document) error {
	document.normalize()
	if len(document.Categories) > MaxCategories || !expandedExists(document, document.ExpandedCategory) {
		return ErrCorrupt
	}
	categoryIDs := map[uuid.UUID]bool{}
	categoryNames := map[string]bool{}
	for _, category := range document.Categories {
		if category.ID == uuid.Nil() || !ValidCategoryName(category.Name) || categoryIDs[category.ID] || categoryNames[category.Name] {
			return ErrCorrupt
		}
		categoryIDs[category.ID] = true
		categoryNames[category.Name] = true
	}
	packIDs := map[uuid.UUID]bool{}
	for _, pack := range document.Packs {
		if pack.ID == uuid.Nil() || pack.Revision == 0 || !validResourceName(pack.Name) || packIDs[pack.ID] {
			return ErrCorrupt
		}
		packIDs[pack.ID] = true
	}
	phraseIDs := map[uuid.UUID]bool{}
	phraseTexts := map[string]bool{}
	own := 0
	perPack := map[uuid.UUID]int{}
	for _, phrase := range document.Phrases {
		if phrase.ID == uuid.Nil() || phraseIDs[phrase.ID] || !ValidText(phrase.Text) || !ValidNote(phrase.Note) {
			return ErrCorrupt
		}
		key := packKey(phrase.Pack) + "\x00" + phrase.Text
		if phraseTexts[key] {
			return ErrCorrupt
		}
		phraseIDs[phrase.ID] = true
		phraseTexts[key] = true
		if phrase.Category != nil && !categoryIDs[*phrase.Category] {
			return ErrCorrupt
		}
		if phrase.Pack == nil {
			own++
		} else if !packIDs[*phrase.Pack] {
			return ErrCorrupt
		} else {
			perPack[*phrase.Pack]++
		}
	}
	if own > MaxOwnPhrases {
		return ErrCorrupt
	}
	for _, count := range perPack {
		if count > MaxPackPhrases {
			return ErrCorrupt
		}
	}
	return nil
}

func packKey(pack *uuid.UUID) string {
	if pack == nil {
		return ""
	}
	return pack.String()
}

func expandedExists(document *Document, value string) bool {
	if value == "" || value == "all" {
		return true
	}
	return slices.ContainsFunc(document.Categories, func(category Category) bool { return category.ID.String() == value })
}

func checkCategoryName(document *Document, id *uuid.UUID, name string) error {
	if !ValidCategoryName(name) {
		return ErrCategoryInvalid
	}
	if slices.ContainsFunc(document.Categories, func(category Category) bool { return (id == nil || category.ID != *id) && category.Name == name }) {
		return ErrCategoryDuplicate
	}
	return nil
}

func phraseIndex(document *Document, id uuid.UUID) (int, bool) {
	index := slices.IndexFunc(document.Phrases, func(phrase Phrase) bool { return phrase.ID == id })
	return index, index >= 0
}

func samePack(left, right *uuid.UUID) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func cloneUUID(value *uuid.UUID) *uuid.UUID {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func (e errorCode) Error() string { return string(e) }

type errorCode string

func ErrorCode(err error) string {
	switch {
	case errors.Is(err, ErrIO):
		return "common_phrases_io"
	case errors.Is(err, ErrCorrupt):
		return "common_phrases_corrupt"
	case errors.Is(err, ErrInvalid):
		return "common_phrases_invalid"
	case errors.Is(err, ErrInvalidNote):
		return "common_phrases_note_invalid"
	case errors.Is(err, ErrDuplicate):
		return "common_phrases_duplicate"
	case errors.Is(err, ErrLimit):
		return "common_phrases_limit"
	case errors.Is(err, ErrTooLarge):
		return "common_phrases_too_large"
	case errors.Is(err, ErrNotFound):
		return "common_phrases_not_found"
	case errors.Is(err, ErrCategoryInvalid):
		return "common_phrases_category_invalid"
	case errors.Is(err, ErrCategoryDuplicate):
		return "common_phrases_category_duplicate"
	case errors.Is(err, ErrCategoryLimit):
		return "common_phrases_category_limit"
	default:
		return "common_phrases_io"
	}
}
