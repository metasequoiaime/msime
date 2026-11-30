// Package library 管理命名触屏皮肤库。
package library

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rivo/uniseg"
	"msime/core/base/filelock"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/prefs"
	"uuid"
)

const (
	maxItems = 12
	maxBytes = 9_000_000
)

type Item struct {
	ID     uuid.UUID                     `json:"id"`
	Name   string                        `json:"name"`
	Design prefs.TouchKeyboardSkinDesign `json:"design"`
}

type ErrorKind string

const (
	ErrorStorage   ErrorKind = "storage"
	ErrorFormat    ErrorKind = "format"
	ErrorInvalid   ErrorKind = "invalid"
	ErrorFull      ErrorKind = "full"
	ErrorName      ErrorKind = "name"
	ErrorDuplicate ErrorKind = "duplicate"
	ErrorNotFound  ErrorKind = "not_found"
)

type Error struct {
	Kind ErrorKind
	Err  error
}

func (e *Error) Error() string { return string(e.Kind) }

type Store struct {
	directory string
}

func New(stateDirectory string) *Store {
	return &Store{directory: filepath.Join(stateDirectory, "CustomSkins")}
}

func (s *Store) Load() ([]Item, error) {
	guard, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer guard.Release()
	return s.readLocked()
}

func (s *Store) Create(name string, design prefs.TouchKeyboardSkinDesign) ([]Item, error) {
	return s.mutate(func(items *[]Item) error {
		if len(*items) >= maxItems {
			return &Error{Kind: ErrorFull}
		}
		name, err := normalizeName(name)
		if err != nil {
			return err
		}
		if duplicateName(*items, nil, name) {
			return &Error{Kind: ErrorDuplicate}
		}
		*items = append(*items, Item{ID: uuid.New(), Name: name, Design: design.Normalized()})
		return nil
	})
}

// ImportDownload 按社区发布的稳定 ID 保存皮肤。重复下载只刷新设计，保留用户本地名称。
func (s *Store) ImportDownload(id uuid.UUID, name string, design prefs.TouchKeyboardSkinDesign) (Item, error) {
	if id == uuid.Nil() {
		return Item{}, &Error{Kind: ErrorInvalid}
	}
	guard, err := s.lock()
	if err != nil {
		return Item{}, err
	}
	defer guard.Release()
	items, err := s.readLocked()
	if err != nil {
		return Item{}, err
	}
	for index := range items {
		if items[index].ID == id {
			items[index].Design = design.Normalized()
			if err := s.writeLocked(guard, items); err != nil {
				return Item{}, err
			}
			return items[index], nil
		}
	}
	if len(items) >= maxItems {
		return Item{}, &Error{Kind: ErrorFull}
	}
	name, err = normalizeName(name)
	if err != nil {
		return Item{}, err
	}
	name, err = uniqueImportName(items, name)
	if err != nil {
		return Item{}, err
	}
	item := Item{ID: id, Name: name, Design: design.Normalized()}
	items = append(items, item)
	if err := s.writeLocked(guard, items); err != nil {
		return Item{}, err
	}
	return item, nil
}

func (s *Store) Rename(id uuid.UUID, name string) ([]Item, error) {
	return s.mutate(func(items *[]Item) error {
		name, err := normalizeName(name)
		if err != nil {
			return err
		}
		if duplicateName(*items, &id, name) {
			return &Error{Kind: ErrorDuplicate}
		}
		for index := range *items {
			if (*items)[index].ID == id {
				(*items)[index].Name = name
				return nil
			}
		}
		return &Error{Kind: ErrorNotFound}
	})
}

func (s *Store) Update(id uuid.UUID, design prefs.TouchKeyboardSkinDesign) ([]Item, error) {
	return s.mutate(func(items *[]Item) error {
		for index := range *items {
			if (*items)[index].ID == id {
				(*items)[index].Design = design.Normalized()
				return nil
			}
		}
		return &Error{Kind: ErrorNotFound}
	})
}

func (s *Store) Delete(id uuid.UUID) ([]Item, error) {
	return s.mutate(func(items *[]Item) error {
		for index := range *items {
			if (*items)[index].ID == id {
				*items = append((*items)[:index], (*items)[index+1:]...)
				return nil
			}
		}
		return &Error{Kind: ErrorNotFound}
	})
}

func (s *Store) mutate(change func(*[]Item) error) ([]Item, error) {
	guard, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer guard.Release()
	items, err := s.readLocked()
	if err != nil {
		return nil, err
	}
	if err := change(&items); err != nil {
		return nil, err
	}
	// The closure edits the slice backing array. Re-read the result from the file only after writing it.
	if err := s.writeLocked(guard, items); err != nil {
		return nil, err
	}
	return s.readLocked()
}

func (s *Store) lock() (*filelock.Scoped, error) {
	if ok, err := storage.CreateDirectoryAndCheck(s.directory); err != nil || !ok {
		return nil, &Error{Kind: ErrorStorage, Err: err}
	}
	lockFile, err := storage.OpenPrivateLockFile(filepath.Join(s.directory, "library.lock"))
	if err != nil {
		return nil, &Error{Kind: ErrorStorage, Err: err}
	}
	guard, err := filelock.Exclusive(lockFile)
	if err != nil {
		return nil, &Error{Kind: ErrorStorage, Err: err}
	}
	return guard, nil
}

func (s *Store) readLocked() ([]Item, error) {
	file, err := storage.OpenPrivateFile(filepath.Join(s.directory, "library.json"))
	if errors.Is(err, os.ErrNotExist) {
		return []Item{}, nil
	}
	if err != nil {
		return nil, &Error{Kind: ErrorInvalid, Err: err}
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > maxBytes {
		return nil, &Error{Kind: ErrorInvalid, Err: err}
	}
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, &Error{Kind: ErrorInvalid, Err: err}
	}
	var items []Item
	if err := sjson.Unmarshal(data, &items); err != nil {
		return nil, &Error{Kind: ErrorFormat, Err: err}
	}
	if len(items) > maxItems {
		return nil, &Error{Kind: ErrorInvalid}
	}
	seenIDs := make(map[uuid.UUID]struct{}, len(items))
	seenNames := make(map[string]struct{}, len(items))
	for index := range items {
		if items[index].ID == uuid.Nil() {
			return nil, &Error{Kind: ErrorInvalid}
		}
		name, err := normalizeName(items[index].Name)
		if err != nil {
			return nil, &Error{Kind: ErrorInvalid}
		}
		items[index].Name = name
		items[index].Design = items[index].Design.Normalized()
		if _, exists := seenIDs[items[index].ID]; exists {
			return nil, &Error{Kind: ErrorInvalid}
		}
		if _, exists := seenNames[name]; exists {
			return nil, &Error{Kind: ErrorInvalid}
		}
		seenIDs[items[index].ID] = struct{}{}
		seenNames[name] = struct{}{}
	}
	return items, nil
}

func (s *Store) writeLocked(_ *filelock.Scoped, items []Item) error {
	data, err := sjson.MarshalPretty(items)
	if err != nil || len(data) > maxBytes {
		return &Error{Kind: ErrorInvalid, Err: err}
	}
	directory, err := storage.OpenPrivateDirectory(s.directory)
	if err != nil {
		return &Error{Kind: ErrorStorage, Err: err}
	}
	defer directory.Close()
	if err := directory.WriteFile("library.json", data); err != nil {
		return &Error{Kind: ErrorStorage, Err: err}
	}
	return nil
}

func normalizeName(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", &Error{Kind: ErrorName}
	}
	clusters := uniseg.NewGraphemes(value)
	var builder strings.Builder
	for index := 0; index < 32 && clusters.Next(); index++ {
		builder.WriteString(clusters.Str())
	}
	return builder.String(), nil
}

func uniqueImportName(items []Item, name string) (string, error) {
	contains := func(candidate string) bool {
		for _, item := range items {
			if item.Name == candidate {
				return true
			}
		}
		return false
	}
	if !contains(name) {
		return name, nil
	}
	for index := 2; index <= maxItems+1; index++ {
		suffix := " (" + strconv.Itoa(index) + ")"
		prefixLength := 32 - uniseg.GraphemeClusterCount(suffix)
		if prefixLength < 0 {
			prefixLength = 0
		}
		clusters := uniseg.NewGraphemes(name)
		var prefix strings.Builder
		for count := 0; count < prefixLength && clusters.Next(); count++ {
			prefix.WriteString(clusters.Str())
		}
		candidate := prefix.String() + suffix
		if !contains(candidate) {
			return candidate, nil
		}
	}
	return "", &Error{Kind: ErrorDuplicate}
}

func duplicateName(items []Item, excluded *uuid.UUID, name string) bool {
	for _, item := range items {
		if (excluded == nil || item.ID != *excluded) && item.Name == name {
			return true
		}
	}
	return false
}
