// Package mentions 按 Rust client-services 的私有文档格式保存 @ 模式名单。
package mentions

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/base/text"
)

const (
	MaxEntries       = 1_000
	MaxTextUTF16     = 199
	MaxKeyBytes      = 64
	MaxDocumentBytes = 1024 * 1024
	formatVersion    = 1
	documentName     = "mentions.json"
	lockName         = "mentions.lock"
)

// Entry 是 @ 模式名单中的一条记录。
type Entry struct {
	_     sjson.DenyUnknownFields
	Text  string `json:"text"`
	Key   string `json:"key"`
	Phone string `json:"phone"`
}

type document struct {
	_             sjson.DenyUnknownFields
	FormatVersion uint32  `json:"format_version"`
	Entries       []Entry `json:"entries"`
}

// Error 保存 plugins wire 方法使用的稳定错误码和可选详情。
type Error struct {
	Code   string
	Detail string
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Code
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Detail)
}

func invalid(detail string) *Error { return &Error{Code: "mention_invalid", Detail: detail} }
func formatError() *Error          { return &Error{Code: "mention_format"} }
func storageError() *Error         { return &Error{Code: "mention_storage"} }
func ioError() *Error              { return &Error{Code: "storage"} }

// Store 读取并替换 plugins 目录下的名单。
type Store struct{ directory string }

func New(directory string) Store { return Store{directory: directory} }

// Load 在文档尚未创建时返回空名单。
func (s Store) Load() ([]Entry, error) {
	path := filepath.Join(s.directory, documentName)
	if err := storage.RejectSymlink(path); err != nil {
		return nil, storageError()
	}
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return []Entry{}, nil
	}
	if err != nil {
		return nil, ioError()
	}
	if !info.Mode().IsRegular() || info.Mode()&fs.ModeSymlink != 0 {
		return nil, storageError()
	}
	file, err := storage.OpenPrivateFileIn(path)
	if err != nil {
		return nil, ioError()
	}
	defer file.Close()
	bytes, err := boundedio.ReadBoundedFileWith(file, MaxDocumentBytes,
		func() error { return formatError() },
		func(error) error { return ioError() })
	if err != nil {
		return nil, err
	}
	var value document
	if sjson.Unmarshal(bytes, &value) != nil || value.FormatVersion != formatVersion || check(value.Entries) != nil {
		return nil, formatError()
	}
	return value.Entries, nil
}

// Save 校验名单并在持有 mentions.lock 时原子替换文档。
func (s Store) Save(entries []Entry) error {
	if err := check(entries); err != nil {
		return err
	}
	if ok, err := storage.CreateDirectoryAndCheck(s.directory); err != nil || !ok {
		return storageError()
	}
	directory, err := storage.OpenPrivateDirectory(s.directory)
	if err != nil {
		return storageError()
	}
	defer directory.Close()
	lockFile, err := directory.OpenLockFile(lockName)
	if err != nil {
		return storageError()
	}
	guard, err := filelock.Exclusive(lockFile)
	if err != nil {
		return storageError()
	}
	defer guard.Release()
	bytes, err := json.MarshalIndent(document{FormatVersion: formatVersion, Entries: entries}, "", "  ")
	if err != nil {
		return formatError()
	}
	if uint64(len(bytes)) > MaxDocumentBytes {
		return invalid("名单太大")
	}
	if err := directory.WriteFile(documentName, bytes); err != nil {
		return ioError()
	}
	return nil
}

func check(entries []Entry) error {
	if len(entries) > MaxEntries {
		return invalid("名单里的条目太多")
	}
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if err := ValidateEntry(entry); err != nil {
			return err
		}
		if _, exists := seen[entry.Text]; exists {
			return invalid(fmt.Sprintf("「%s」重复了", entry.Text))
		}
		seen[entry.Text] = struct{}{}
	}
	return nil
}

// ValidateEntry 检查 Engine 看到名单前必须满足的限制。
func ValidateEntry(entry Entry) error {
	if strings.TrimSpace(entry.Text) == "" || !utf8.ValidString(entry.Text) ||
		text.HasDisallowedControlWithAllowed(entry.Text, nil) || !text.IsBoundedUTF16(entry.Text, MaxTextUTF16) {
		return invalid(fmt.Sprintf("「%s」为空或太长", entry.Text))
	}
	if len(entry.Key) > MaxKeyBytes || (entry.Key != "" && !validKey(entry.Key)) {
		return invalid(fmt.Sprintf("「%s」的拼音只能是小写字母，音节之间用 ' 分隔", entry.Text))
	}
	if !utf8.ValidString(entry.Phone) || !text.IsBoundedUTF16(entry.Phone, 64) || text.HasDisallowedControlWithAllowed(entry.Phone, nil) {
		return invalid(fmt.Sprintf("「%s」的手机号格式无效", entry.Text))
	}
	return nil
}

func validKey(key string) bool {
	for _, syllable := range strings.Split(key, "'") {
		if syllable == "" || !text.IsASCIILowercase(syllable) {
			return false
		}
	}
	return true
}

// DocumentPath 返回输入宿主监视的文档路径。
func DocumentPath(directory string) string { return filepath.Join(directory, documentName) }

// LockPath 返回写入方使用的锁路径。
func LockPath(directory string) string { return filepath.Join(directory, lockName) }
