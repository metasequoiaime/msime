package collections

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	importx "msime/core/dictionary/import"
	"uuid"
)

const (
	DirectoryName        = "DictionaryCollections"
	maxIndexBytes        = 1 << 20
	maxCollectionBytes   = 48 << 20
	maxOutboxBytes       = 96 << 20
	maxCollections       = 32
	maxCollectionEntries = 50_000
	maxNameChars         = 32
	maxValueBytes        = 1024
)

var formats = [...]string{"txt", "standard", "windows", "hans", "rime", "gboard", "scel"}

type source struct {
	sjson.DenyUnknownFields
	Type       string    `json:"type"`
	Format     string    `json:"format,omitzero"`
	ResourceID uuid.UUID `json:"resource_id,omitzero"`
	Revision   uint32    `json:"revision,omitzero"`
}

type metadata struct {
	sjson.DenyUnknownFields
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"`
	Source     source    `json:"source"`
	Enabled    bool      `json:"enabled"`
	EntryCount int       `json:"entry_count"`
}

type indexFile struct {
	sjson.DenyUnknownFields
	Version     uint32     `json:"version"`
	Collections []metadata `json:"collections"`
}

type word struct {
	sjson.DenyUnknownFields
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Value  string `json:"value"`
	Weight int64  `json:"weight"`
}

type Word = word

type collectionFile struct {
	sjson.DenyUnknownFields
	ID      uuid.UUID `json:"id"`
	Kind    string    `json:"kind"`
	Entries []word    `json:"entries"`
}

type outboxOperation struct {
	sjson.DenyUnknownFields
	Op         string    `json:"op"`
	Collection uuid.UUID `json:"collection"`
	Word       word      `json:"word"`
}

type outboxFile struct {
	sjson.DenyUnknownFields
	Operations []outboxOperation `json:"operations"`
}

type preexistingFile struct {
	sjson.DenyUnknownFields
	Identities []string `json:"identities"`
}

type Collection struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"`
	Source     source    `json:"source"`
	Enabled    bool      `json:"enabled"`
	EntryCount int       `json:"entry_count"`
	Pending    int       `json:"pending"`
}

type ImportReport struct {
	Imported      int               `json:"imported"`
	Duplicates    int               `json:"duplicates"`
	Failed        int               `json:"failed"`
	FirstFailures []importx.Failure `json:"first_failures"`
	Truncated     bool              `json:"truncated"`
	Swapped       bool              `json:"swapped"`
}

type View struct {
	Collections       []Collection  `json:"collections"`
	Formats           []string      `json:"formats"`
	OutboxPending     int           `json:"outbox_pending"`
	Import            *ImportReport `json:"import,omitempty"`
	Queued            *int          `json:"queued,omitempty"`
	Sent              *int          `json:"sent,omitempty"`
	ThirdPartyMatches *[]int        `json:"third_party_matches,omitempty"`
}

// Load 读取命名词库的完整只读视图。它持有 index.json.lock，和 Rust 的 load 使用同一目录与文件边界。
func Load(preferencesDirectory string) (View, error) {
	if !pathtrust.IsAbs(preferencesDirectory) {
		return View{}, ErrCorrupt
	}
	directory := filepath.Join(preferencesDirectory, DirectoryName)
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return View{}, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return View{}, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("index.json.lock")
	if err != nil {
		return View{}, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return View{}, ErrStorage
	}
	defer lock.Release()
	index, err := readJSON[indexFile](private, "index.json", maxIndexBytes)
	if err != nil {
		return View{}, err
	}
	if index == nil {
		index = &indexFile{Version: 1, Collections: []metadata{}}
	}
	if err := validateIndex(*index); err != nil {
		return View{}, err
	}
	pending, err := readOutbox(private)
	if err != nil {
		return View{}, err
	}
	if preexisting, err := readJSON[preexistingFile](private, "preexisting.json", maxOutboxBytes); err != nil {
		return View{}, err
	} else if preexisting != nil {
		for _, identity := range preexisting.Identities {
			if identity == "" {
				return View{}, ErrCorrupt
			}
		}
	}
	view := View{Collections: make([]Collection, 0, len(index.Collections)), Formats: append([]string(nil), formats[:]...)}
	for _, item := range index.Collections {
		file, err := readJSON[collectionFile](private, item.ID.String()+".json", maxCollectionBytes)
		if err != nil {
			return View{}, err
		}
		if file == nil || !validCollection(item, *file) {
			return View{}, ErrCorrupt
		}
		view.Collections = append(view.Collections, Collection{ID: item.ID, Name: item.Name, Kind: item.Kind, Source: item.Source, Enabled: item.Enabled, EntryCount: item.EntryCount, Pending: pending[item.ID]})
	}
	view.OutboxPending = pending.total()
	return view, nil
}

// Create 新建一个启用的空用户词库集合。
func Create(preferencesDirectory, name, kind string) (View, error) {
	if !pathtrust.IsAbs(preferencesDirectory) || !validName(name) || !validKind(kind) {
		return View{}, ErrInvalid
	}
	directory := filepath.Join(preferencesDirectory, DirectoryName)
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return View{}, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return View{}, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("index.json.lock")
	if err != nil {
		return View{}, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return View{}, ErrStorage
	}
	locked := true
	defer func() {
		if locked {
			_ = lock.Release()
		}
	}()
	index, err := readJSON[indexFile](private, "index.json", maxIndexBytes)
	if err != nil {
		return View{}, err
	}
	if index == nil {
		index = &indexFile{Version: 1, Collections: []metadata{}}
	}
	if err := validateIndex(*index); err != nil {
		return View{}, err
	}
	if len(index.Collections) >= maxCollections {
		return View{}, ErrLimit
	}
	id := uuid.New()
	item := metadata{ID: id, Name: name, Kind: kind, Source: source{Type: "user"}, Enabled: true, EntryCount: 0}
	index.Collections = append(index.Collections, item)
	collection := collectionFile{ID: id, Kind: kind, Entries: []word{}}
	collectionBytes, err := sjson.Marshal(collection)
	if err != nil || len(collectionBytes) > maxCollectionBytes {
		return View{}, ErrStorage
	}
	indexBytes, err := sjson.Marshal(*index)
	if err != nil || len(indexBytes) > maxIndexBytes {
		return View{}, ErrStorage
	}
	if err := private.WriteFile(id.String()+".json", collectionBytes); err != nil {
		return View{}, ErrStorage
	}
	if err := private.WriteFile("index.json", indexBytes); err != nil {
		return View{}, ErrStorage
	}
	locked = false
	_ = lock.Release()
	return loadAfterCreate(preferencesDirectory)
}

func loadAfterCreate(preferencesDirectory string) (View, error) {
	return Load(preferencesDirectory)
}

// Rename 修改用户集合名称，不触碰集合词条和待发送队列。
func Rename(preferencesDirectory, idText, name string) (View, error) {
	if !pathtrust.IsAbs(preferencesDirectory) || !validName(name) {
		return View{}, ErrInvalidName
	}
	id, err := uuid.Parse(idText)
	if err != nil || id == uuid.Nil() {
		return View{}, ErrInvalid
	}
	directory := filepath.Join(preferencesDirectory, DirectoryName)
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return View{}, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("index.json.lock")
	if err != nil {
		return View{}, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return View{}, ErrStorage
	}
	locked := true
	defer func() {
		if locked {
			_ = lock.Release()
		}
	}()
	index, err := readJSON[indexFile](private, "index.json", maxIndexBytes)
	if err != nil || index == nil {
		return View{}, ErrCorrupt
	}
	if err := validateIndex(*index); err != nil {
		return View{}, err
	}
	found := false
	for position := range index.Collections {
		if index.Collections[position].ID == id {
			index.Collections[position].Name = name
			found = true
			break
		}
	}
	if !found {
		return View{}, ErrNotFound
	}
	data, err := sjson.Marshal(*index)
	if err != nil || len(data) > maxIndexBytes {
		return View{}, ErrStorage
	}
	if err := private.WriteFile("index.json", data); err != nil {
		return View{}, ErrStorage
	}
	locked = false
	_ = lock.Release()
	return Load(preferencesDirectory)
}

// Delete 删除集合，并按 Rust 的规则排入必要的个人词库删除操作。
func Delete(preferencesDirectory, idText string) (View, error) {
	return deleteCollection(preferencesDirectory, idText)
}

// SetEnabled 切换集合启用状态，并更新个人词库待发送队列。
func SetEnabled(preferencesDirectory, idText string, enabled bool) (View, error) {
	return setEnabledCollection(preferencesDirectory, idText, enabled)
}

// AddWords 往集合追加词条。
func AddWords(preferencesDirectory, idText string, entries []Word) (View, error) {
	return mutateCollection(preferencesDirectory, idText, entries, false)
}

// RemoveWords 从集合移除词条。
func RemoveWords(preferencesDirectory, idText string, entries []Word) (View, error) {
	return mutateCollection(preferencesDirectory, idText, entries, true)
}

func prunePreexisting(directory *storage.Directory, index indexFile) error {
	preexisting, err := readJSON[preexistingFile](directory, "preexisting.json", maxOutboxBytes)
	if err != nil || preexisting == nil {
		if err != nil {
			return err
		}
		return nil
	}
	held := make(map[string]struct{})
	for _, item := range index.Collections {
		file, err := readJSON[collectionFile](directory, item.ID.String()+".json", maxCollectionBytes)
		if err != nil || file == nil || !validCollection(item, *file) {
			return ErrCorrupt
		}
		for _, entry := range file.Entries {
			held[wordIdentity(entry)] = struct{}{}
		}
	}
	filtered := make([]string, 0, len(preexisting.Identities))
	changed := false
	for _, identity := range preexisting.Identities {
		if _, ok := held[identity]; ok {
			filtered = append(filtered, identity)
		} else {
			changed = true
		}
	}
	if !changed {
		return nil
	}
	data, err := sjson.Marshal(preexistingFile{Identities: filtered})
	if err != nil || len(data) > maxOutboxBytes {
		return ErrStorage
	}
	if err := directory.WriteFile("preexisting.json", data); err != nil {
		return ErrStorage
	}
	return nil
}

// ThirdPartyMatches 返回候选词中命中 SCEL 导入集合的下标。
func ThirdPartyMatches(preferencesDirectory string, candidates []Word) (View, error) {
	if len(candidates) > 128 {
		return View{}, ErrInvalid
	}
	view, err := Load(preferencesDirectory)
	if err != nil {
		return View{}, err
	}
	directory := filepath.Join(preferencesDirectory, DirectoryName)
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return View{}, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("index.json.lock")
	if err != nil {
		return View{}, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return View{}, ErrStorage
	}
	defer lock.Release()
	index, err := readJSON[indexFile](private, "index.json", maxIndexBytes)
	if err != nil {
		return View{}, ErrCorrupt
	}
	if index == nil {
		empty := []int{}
		view.ThirdPartyMatches = &empty
		return view, nil
	}
	wanted := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		wanted[thirdPartyIdentity(candidate)] = struct{}{}
	}
	found := make(map[string]struct{})
	for _, item := range index.Collections {
		if item.Source.Type != "import" || item.Source.Format != "scel" {
			continue
		}
		file, err := readJSON[collectionFile](private, item.ID.String()+".json", maxCollectionBytes)
		if err != nil || file == nil || !validCollection(item, *file) {
			return View{}, ErrCorrupt
		}
		for _, entry := range file.Entries {
			identity := thirdPartyIdentity(entry)
			if _, ok := wanted[identity]; ok {
				found[identity] = struct{}{}
			}
		}
	}
	matches := make([]int, 0)
	for index, candidate := range candidates {
		if _, ok := found[thirdPartyIdentity(candidate)]; ok {
			matches = append(matches, index)
		}
	}
	view.ThirdPartyMatches = &matches
	return view, nil
}

func thirdPartyIdentity(item word) string {
	kind := item.Kind
	if kind == "wubi98" || kind == "wubixsj" {
		kind = "wubi"
	}
	var key strings.Builder
	for _, r := range item.Key {
		if r == '\'' || r == '-' || unicode.IsSpace(r) {
			continue
		}
		key.WriteString(strings.ToLower(string(r)))
	}
	return kind + "\x00" + key.String() + "\x00" + item.Value
}

type pendingCounts map[uuid.UUID]int

func (p pendingCounts) total() int { return p[uuid.Nil()] }

func readOutbox(directory *storage.Directory) (pendingCounts, error) {
	file, err := readOutboxFile(directory)
	if err != nil {
		return nil, err
	}
	pending := pendingCounts{}
	for _, operation := range file.Operations {
		pending[operation.Collection]++
		pending[uuid.Nil()]++
	}
	return pending, nil
}

func readOutboxFile(directory *storage.Directory) (*outboxFile, error) {
	file, err := readJSON[outboxFile](directory, "outbox.json", maxOutboxBytes)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return &outboxFile{}, nil
	}
	seen := make(map[string]struct{}, len(file.Operations))
	for _, operation := range file.Operations {
		if operation.Collection == uuid.Nil() || (operation.Op != "add" && operation.Op != "remove") || !validWord(operation.Word) {
			return nil, ErrCorrupt
		}
		identity := wordIdentity(operation.Word)
		if _, exists := seen[identity]; exists {
			return nil, ErrCorrupt
		}
		seen[identity] = struct{}{}
	}
	return file, nil
}

func validateIndex(index indexFile) error {
	if index.Version != 1 || len(index.Collections) > maxCollections {
		return ErrCorrupt
	}
	seen := make(map[uuid.UUID]struct{}, len(index.Collections))
	for _, item := range index.Collections {
		if item.ID == uuid.Nil() || item.EntryCount < 0 || item.EntryCount > maxCollectionEntries || !seenID(seen, item.ID) || !validName(item.Name) || !validKind(item.Kind) || !validSource(item.Source) {
			return ErrCorrupt
		}
	}
	return nil
}

func seenID(seen map[uuid.UUID]struct{}, id uuid.UUID) bool {
	if _, ok := seen[id]; ok {
		return false
	}
	seen[id] = struct{}{}
	return true
}

func validSource(value source) bool {
	switch value.Type {
	case "user":
		return value.Format == "" && value.ResourceID == uuid.Nil() && value.Revision == 0
	case "import":
		for _, format := range formats {
			if value.Format == format && value.ResourceID == uuid.Nil() && value.Revision == 0 {
				return true
			}
		}
	case "community":
		return value.Format == "" && value.ResourceID != uuid.Nil() && value.Revision != 0
	}
	return false
}

func validCollection(metadata metadata, file collectionFile) bool {
	if file.ID != metadata.ID || file.Kind != metadata.Kind || len(file.Entries) != metadata.EntryCount || len(file.Entries) > maxCollectionEntries {
		return false
	}
	seen := make(map[string]struct{}, len(file.Entries))
	for _, item := range file.Entries {
		if item.Kind != metadata.Kind || !validWord(item) {
			return false
		}
		identity := wordIdentity(item)
		if _, exists := seen[identity]; exists {
			return false
		}
		seen[identity] = struct{}{}
	}
	return true
}

func validKind(kind string) bool {
	switch kind {
	case "pinyin", "wubi", "quickPhrase", "english", "wubi98", "cantonese", "wubixsj":
		return true
	default:
		return false
	}
}

func validWord(item word) bool {
	if !validKind(item.Kind) || item.Key == "" || item.Value == "" || item.Weight < 0 || len(item.Value) > maxValueBytes || strings.ContainsFunc(item.Value, unicode.IsControl) {
		return false
	}
	limit := 512
	switch item.Kind {
	case "wubi", "wubi98", "wubixsj":
		limit = 4
	case "quickPhrase":
		limit = 32
	case "english":
		limit = 64
	}
	return len(item.Key) <= limit && !strings.ContainsFunc(item.Key, unicode.IsControl)
}

func validName(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && uniseg.GraphemeClusterCount(value) <= maxNameChars && !strings.ContainsFunc(value, unicode.IsControl)
}

func wordIdentity(item word) string {
	return fmt.Sprintf("%s:%d:%s%s", item.Kind, len(item.Key), item.Key, item.Value)
}

func readJSON[T any](directory *storage.Directory, name string, maximum int64) (*T, error) {
	file, err := directory.OpenFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, ErrCorrupt
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > maximum {
		return nil, ErrCorrupt
	}
	data, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil || int64(len(data)) > maximum {
		return nil, ErrCorrupt
	}
	var value T
	if err := sjson.Unmarshal(data, &value); err != nil {
		return nil, ErrCorrupt
	}
	return &value, nil
}

type loadError string

func (e loadError) Error() string { return string(e) }

const (
	ErrCorrupt           loadError = "collections_corrupt"
	ErrStorage           loadError = "collections_storage"
	ErrInvalid           loadError = "collections_invalid"
	ErrLimit             loadError = "collections_limit"
	ErrInvalidName       loadError = "collections_name_invalid"
	ErrNotFound          loadError = "collections_not_found"
	ErrBuiltinLocked     loadError = "builtin_locked"
	ErrNeedsRust         loadError = "collections_requires_sync"
	ErrUnsupportedFormat loadError = "unsupported_format"
	ErrImportEmpty       loadError = "import_empty"
	ErrImportTooLarge    loadError = "collections_too_large"
	ErrImportControl     loadError = "import_control_characters"
	ErrImportNoUsable    loadError = "import_no_usable_rows"
	ErrImportMalformed   loadError = "import_malformed"
)
