// Package resource 保存用户明确收藏的社区回复模板。
package resource

import (
	"errors"
	"io"
	"io/fs"
	"path/filepath"

	"msime/core/base/filelock"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"uuid"
)

const (
	MaximumBytes = 4_000_000
	MaximumItems = 50
)

type ErrorKind string

const (
	ErrorStorage ErrorKind = "storage"
	ErrorFormat  ErrorKind = "format"
	ErrorInvalid ErrorKind = "invalid"
)

type Error struct {
	Kind ErrorKind
	Err  error
}

func (e *Error) Error() string { return string(e.Kind) }
func (e *Error) Unwrap() error { return e.Err }

type Store struct{ file string }

func New(file string) *Store { return &Store{file: file} }

func (s *Store) Load() ([]Resource, error) {
	lock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer lock.release()
	return lock.read(s.file)
}

func (s *Store) SaveReply(item Resource) error {
	if !item.validateStoredReply() {
		return &Error{Kind: ErrorInvalid}
	}
	lock, err := s.lock()
	if err != nil {
		return err
	}
	defer lock.release()
	items, err := lock.read(s.file)
	if err != nil {
		return err
	}
	found := false
	for index := range items {
		if items[index].ID == item.ID {
			items[index] = item
			found = true
			break
		}
	}
	if !found {
		if len(items) >= MaximumItems {
			return &Error{Kind: ErrorInvalid}
		}
		items = append(items, item)
	}
	return lock.write(s.file, items)
}

func (s *Store) Remove(id uuid.UUID) error {
	lock, err := s.lock()
	if err != nil {
		return err
	}
	defer lock.release()
	items, err := lock.read(s.file)
	if err != nil {
		return err
	}
	remaining := items[:0]
	for _, item := range items {
		if item.ID != id.String() {
			remaining = append(remaining, item)
		}
	}
	return lock.write(s.file, remaining)
}

type lockedStore struct {
	directory *storage.Directory
	lock      *filelock.Scoped
}

func (l *lockedStore) release() {
	_ = l.lock.Release()
	_ = l.directory.Close()
}

func (l *lockedStore) read(filePath string) ([]Resource, error) {
	name := filepath.Base(filePath)
	file, err := l.directory.OpenFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return []Resource{}, nil
	}
	if err != nil {
		return nil, &Error{Kind: ErrorFormat, Err: err}
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > MaximumBytes {
		return nil, &Error{Kind: ErrorFormat, Err: err}
	}
	data, err := io.ReadAll(io.LimitReader(file, MaximumBytes+1))
	if err != nil || len(data) > MaximumBytes {
		return nil, &Error{Kind: ErrorFormat, Err: err}
	}
	var items []Resource
	if err := sjson.Unmarshal(data, &items); err != nil || len(items) > MaximumItems {
		return nil, &Error{Kind: ErrorFormat, Err: err}
	}
	seen := make(map[string]struct{}, len(items))
	for i := range items {
		item := &items[i]
		if !item.validateStoredReply() {
			return nil, &Error{Kind: ErrorFormat}
		}
		if _, ok := seen[item.ID]; ok {
			return nil, &Error{Kind: ErrorFormat}
		}
		seen[item.ID] = struct{}{}
	}
	return items, nil
}

func (l *lockedStore) write(filePath string, items []Resource) error {
	data, err := sjson.MarshalPretty(items)
	if err != nil || len(data) > MaximumBytes {
		return &Error{Kind: ErrorInvalid, Err: err}
	}
	if err := l.directory.WriteFile(filepath.Base(filePath), data); err != nil {
		return &Error{Kind: ErrorStorage, Err: err}
	}
	return nil
}

func (s *Store) lock() (*lockedStore, error) {
	if !filepath.IsAbs(s.file) || len(s.file) > 16*1024 {
		return nil, &Error{Kind: ErrorStorage}
	}
	if err := storage.RejectSymlink(s.file); err != nil {
		return nil, &Error{Kind: ErrorStorage, Err: err}
	}
	parent := filepath.Dir(s.file)
	if ok, err := storage.CreateDirectoryAndCheck(parent); err != nil || !ok {
		return nil, &Error{Kind: ErrorStorage, Err: err}
	}
	directory, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		return nil, &Error{Kind: ErrorStorage, Err: err}
	}
	lockFile, err := directory.OpenLockFile(filepath.Base(s.file) + ".lock")
	if err != nil {
		directory.Close()
		return nil, &Error{Kind: ErrorStorage, Err: err}
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		directory.Close()
		return nil, &Error{Kind: ErrorStorage, Err: err}
	}
	return &lockedStore{directory: directory, lock: lock}, nil
}
