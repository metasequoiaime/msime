package history

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"

	"msime/core/base/boundedio"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const (
	// MaxCategories is how many categories the catalog holds.
	MaxCategories = 5
	// MaxCategoryNameCharacters is how many grapheme clusters a category name may hold.
	MaxCategoryNameCharacters = 12
	maxCatalogBytes           = 8192
)

// reservedCategoryNames are the names the hosts already show for their built-in views.
var reservedCategoryNames = []string{"本机", "云端", "全部记录", "未分类"}

// Category is one user category, ClipboardCategory in Rust; its JSON form is {"id","name"} with unknown members rejected.
type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// storedCategory reads a Category; both members are required, as in Rust.
type storedCategory struct {
	ID   *string `json:"id"`
	Name *string `json:"name"`
	_    sjson.DenyUnknownFields
}

func invalidCategory() error { return invalidInput("invalid clipboard category") }

func invalidCatalog() error { return invalidData("invalid clipboard categories document") }

func normalizedName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || slices.Contains(reservedCategoryNames, name) || len(name) > 1024 || !validCategoryText(name) || uniseg.GraphemeClusterCount(name) > MaxCategoryNameCharacters {
		return "", invalidCategory()
	}
	return name, nil
}

// validCategoryText refuses a control character (general category Cc, char::is_control) and invalid UTF-8, which no Rust caller can pass.
func validCategoryText(name string) bool {
	if !utf8.ValidString(name) {
		return false
	}
	return !strings.ContainsFunc(name, unicode.IsControl)
}

func retainCategory(entry *Entry, categories []Category) {
	if entry.CategoryID == nil {
		return
	}
	id := *entry.CategoryID
	if !slices.ContainsFunc(categories, func(category Category) bool { return category.ID == id }) {
		entry.CategoryID = nil
	}
}

func (s *Store) categoriesPath() string {
	return s.path + ".categories.json"
}

// Categories reads the catalog beside the history. A missing catalog means no categories yet; a damaged one fails with ErrInvalidData and is never overwritten. The catalog shares the history's writer lock.
func (s *Store) Categories() ([]Category, error) {
	path := s.categoriesPath()
	if parent := s.parent(); parent != "" {
		if err := storage.RejectSymlink(parent); err != nil {
			return nil, err
		}
	}
	if err := storage.RejectSymlink(path); err != nil {
		return nil, err
	}
	file, err := storage.OpenPrivateFileIn(path)
	if errors.Is(err, fs.ErrNotExist) {
		return []Category{}, nil
	}
	if err != nil {
		return nil, err
	}
	data, err := boundedio.ReadBoundedFile(file, maxCatalogBytes, func() error {
		return invalidData("clipboard categories exceed size limit")
	})
	file.Close()
	if err != nil {
		return nil, err
	}
	var stored []storedCategory
	if sjson.Unmarshal(data, &stored) != nil {
		return nil, invalidCatalog()
	}
	if len(stored) > MaxCategories {
		return nil, invalidCatalog()
	}
	categories := make([]Category, 0, len(stored))
	for _, value := range stored {
		if value.ID == nil || value.Name == nil {
			return nil, invalidCatalog()
		}
		category := Category{ID: *value.ID, Name: *value.Name}
		if !categoryIDIsValid(category.ID) {
			return nil, invalidCatalog()
		}
		if name, err := normalizedName(category.Name); err != nil || name != category.Name {
			return nil, invalidCatalog()
		}
		if slices.ContainsFunc(categories, func(previous Category) bool {
			return previous.ID == category.ID || previous.Name == category.Name
		}) {
			return nil, invalidCatalog()
		}
		categories = append(categories, category)
	}
	return categories, nil
}

func (s *Store) persistCategories(categories []Category) error {
	if categories == nil {
		categories = []Category{}
	}
	data, err := sjson.Marshal(categories)
	if err != nil {
		return err
	}
	return writePrivate(s.parentOrDot(), s.categoriesPath(), data, "invalid clipboard category")
}

// AddCategory adds a category named name (trimmed) with a new random id. It fails with ErrInvalidInput for a name that is blank, reserved, has a control character, is longer than MaxCategoryNameCharacters grapheme clusters or already used, and when the catalog is full.
func (s *Store) AddCategory(name string) (Category, error) {
	name, err := normalizedName(name)
	if err != nil {
		return Category{}, err
	}
	lock, err := s.lockWriter()
	if err != nil {
		return Category{}, err
	}
	defer lock.Release()
	categories, err := s.Categories()
	if err != nil {
		return Category{}, err
	}
	if len(categories) >= MaxCategories || slices.ContainsFunc(categories, func(category Category) bool { return category.Name == name }) {
		return Category{}, invalidCategory()
	}
	id, err := newCategoryID()
	if err != nil {
		return Category{}, err
	}
	category := Category{ID: id, Name: name}
	categories = append(categories, category)
	if err := s.persistCategories(categories); err != nil {
		return Category{}, err
	}
	return category, nil
}

// RenameCategory renames the category id. It reports false when there is no such category and fails with ErrInvalidInput when another category already has the name.
func (s *Store) RenameCategory(id, name string) (bool, error) {
	name, err := normalizedName(name)
	if err != nil {
		return false, err
	}
	lock, err := s.lockWriter()
	if err != nil {
		return false, err
	}
	defer lock.Release()
	categories, err := s.Categories()
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(categories, func(category Category) bool { return category.ID != id && category.Name == name }) {
		return false, invalidCategory()
	}
	index := slices.IndexFunc(categories, func(category Category) bool { return category.ID == id })
	if index < 0 {
		return false, nil
	}
	categories[index].Name = name
	if err := s.persistCategories(categories); err != nil {
		return false, err
	}
	return true, nil
}

// RemoveCategory removes the category from the catalog only. Entries that still name it fall back to uncategorized when they are read or the history is next written, which avoids a transaction across two files and never loses an entry.
func (s *Store) RemoveCategory(id string) (bool, error) {
	lock, err := s.lockWriter()
	if err != nil {
		return false, err
	}
	defer lock.Release()
	categories, err := s.Categories()
	if err != nil {
		return false, err
	}
	count := len(categories)
	categories = slices.DeleteFunc(categories, func(category Category) bool { return category.ID == id })
	if count == len(categories) {
		return false, nil
	}
	if err := s.persistCategories(categories); err != nil {
		return false, err
	}
	return true, nil
}

// SetCategory moves the entry with text into category id, or out of every category when id is nil. The entry is found by its text, and the catalog is read again, so neither a stale row index nor a stale catalog is trusted. It reports false when there is no such entry and fails with ErrInvalidInput for an unknown category.
func (s *Store) SetCategory(text string, id *string) (bool, error) {
	lock, err := s.lockWriter()
	if err != nil {
		return false, err
	}
	defer lock.Release()
	latest, err := s.reload()
	if err != nil {
		return false, err
	}
	categories, err := latest.Categories()
	if err != nil {
		return false, err
	}
	if id != nil && !slices.ContainsFunc(categories, func(category Category) bool { return category.ID == *id }) {
		return false, invalidCategory()
	}
	index := slices.IndexFunc(latest.entries, func(entry Entry) bool { return entry.Text == text })
	if index < 0 {
		s.entries = latest.entries
		return false, nil
	}
	latest.entries[index].CategoryID = cloneString(id)
	if err := s.persist(latest.entries); err != nil {
		return false, err
	}
	s.entries = latest.entries
	return true, nil
}

// newCategoryID is uuid::Uuid::new_v4().to_string(): 122 random bits, version 4, RFC 4122 variant, lowercase and hyphenated. The root module requires no UUID package, and this is all of it the store needs.
func newCategoryID() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	bytes[6] = bytes[6]&0x0f | 0x40
	bytes[8] = bytes[8]&0x3f | 0x80
	encoded := hex.EncodeToString(bytes[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32], nil
}

// categoryIDIsValid accepts what uuid::Uuid::parse_str accepts (uuid 1.29.0, parser.rs try_parse): 32 hexadecimal digits; or the hyphenated 8-4-4-4-12 form, alone, in braces or after a case-insensitive "urn:uuid:". Any version and variant, digits of either case.
func categoryIDIsValid(id string) bool {
	switch {
	case len(id) == 32:
		return isHexDigits(id)
	case len(id) == 36:
		return isHyphenatedUUID(id)
	case len(id) == 38 && id[0] == '{' && id[37] == '}':
		return isHyphenatedUUID(id[1:37])
	case len(id) == 45 && strings.EqualFold(id[:9], "urn:uuid:"):
		return isHyphenatedUUID(id[9:])
	}
	return false
}

func isHyphenatedUUID(id string) bool {
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return false
	}
	return isHexDigits(id[0:8] + id[9:13] + id[14:18] + id[19:23] + id[24:36])
}

func isHexDigits(value string) bool {
	for index := 0; index < len(value); index++ {
		c := value[index]
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
			return false
		}
	}
	return true
}
