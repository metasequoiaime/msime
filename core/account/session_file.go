package account

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

const (
	AccountSessionFile         = "account-session.json"
	AccountRefreshLockFile     = "account-refresh.lock"
	CloudClipboardKeystoreFile = "cloud-clipboard-keystore"
	maxSessionBytes            = 64 * 1024
	maxKeystoreBytes           = 4096
	refreshLockTimeout         = 20 * time.Second
	refreshLockPoll            = 50 * time.Millisecond
)

// FileSessionStorage 按宿主既有布局原子发布会话；它不持有已加载令牌的缓存。
type FileSessionStorage struct {
	directory string
	layout    SessionFileLayout
}

func NewFileSessionStorage(directory string, layout SessionFileLayout) *FileSessionStorage {
	return &FileSessionStorage{directory: directory, layout: layout}
}

func (s *FileSessionStorage) Directory() string { return s.directory }

func (s *FileSessionStorage) SharedAcrossProcesses() bool { return true }

func (s *FileSessionStorage) createDirectory() error {
	valid, err := storage.CreateDirectoryAndCheck(s.directory)
	if err != nil || !valid {
		return Storage
	}
	info, err := os.Lstat(s.directory)
	if err != nil || !info.IsDir() {
		return Storage
	}
	if tightenSessionDirectory(s.directory, info) != nil {
		return Storage
	}
	return nil
}

func (s *FileSessionStorage) readPrivate(name string, maximum int64) ([]byte, error) {
	return s.readPrivateWithTrust(name, maximum, false)
}

func (s *FileSessionStorage) readPrivateWithTrust(name string, maximum int64, published bool) ([]byte, error) {
	if storage.RejectSymlink(s.directory) != nil {
		return nil, Storage
	}
	directory, err := storage.OpenPrivateDirectory(s.directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, Storage
	}
	defer directory.Close()
	file, err := directory.OpenFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, Storage
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maximum {
		return nil, Storage
	}
	directoryInfo, err := directory.Stat()
	trusted := trustedSessionFile
	if published {
		trusted = trustedPublishedSessionFile
	}
	if err != nil || !trusted(info, directoryInfo) {
		return nil, Storage
	}
	data, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil || int64(len(data)) > maximum {
		return nil, Storage
	}
	return data, nil
}

func (s *FileSessionStorage) writePrivate(name string, data []byte) error {
	if err := s.createDirectory(); err != nil {
		return err
	}
	directory, err := storage.OpenPrivateDirectory(s.directory)
	if err != nil {
		return Storage
	}
	defer directory.Close()
	if directory.WriteFile(name, data) != nil {
		return Storage
	}
	return nil
}

func (s *FileSessionStorage) Load() (*SavedSession, error) {
	data, err := s.readPrivate(AccountSessionFile, maxSessionBytes)
	if err != nil || data == nil {
		return nil, err
	}
	return decodeCurrentSession(data)
}

func decodeCurrentSession(data []byte) (*SavedSession, error) {
	now := time.Now().UnixMilli()
	if now < 0 {
		return nil, Storage
	}
	saved, err := decodeSessionAt(data, uint64(now))
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

func (s *FileSessionStorage) Save(saved SavedSession) error {
	data, err := encodeSession(s.layout, saved)
	if err != nil || len(data) > maxSessionBytes {
		return Storage
	}
	return s.writePrivate(AccountSessionFile, data)
}

func (s *FileSessionStorage) removePrivate(name string) error {
	err := storage.RemovePrivateFile(filepath.Join(s.directory, name))
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return Storage
}

func (s *FileSessionStorage) Clear() error {
	if storage.RejectSymlink(s.directory) != nil {
		return Storage
	}
	// 两份都尝试删除，第一份失败也不能把还能解密云端条目的密钥串留在本机。
	session := s.removePrivate(AccountSessionFile)
	keystore := s.removePrivate(CloudClipboardKeystoreFile)
	if session != nil {
		return session
	}
	return keystore
}

func (s *FileSessionStorage) LoadClipboardKeystore() (*string, error) {
	data, err := s.readPrivate(CloudClipboardKeystoreFile, maxKeystoreBytes)
	if err != nil || data == nil {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, Storage
	}
	value := strings.TrimRight(string(data), "\r\n")
	return &value, nil
}

func (s *FileSessionStorage) SaveClipboardKeystore(value string) error {
	if value == "" || len(value) > maxKeystoreBytes {
		return Storage
	}
	return s.writePrivate(CloudClipboardKeystoreFile, []byte(value))
}

func (s *FileSessionStorage) WithRefreshLock(ctx context.Context, body func() error) error {
	if err := s.createDirectory(); err != nil {
		return err
	}
	file, err := storage.OpenPrivateLockFile(filepath.Join(s.directory, AccountRefreshLockFile))
	if err != nil {
		return Storage
	}
	defer file.Close()
	deadline := time.NewTimer(refreshLockTimeout)
	defer deadline.Stop()
	poll := time.NewTicker(refreshLockPoll)
	defer poll.Stop()
	for {
		if ctx.Err() != nil {
			return Cancelled
		}
		locked, err := filelock.TryLockExclusive(file)
		if err != nil {
			return Storage
		}
		if locked {
			defer filelock.Unlock(file)
			return body()
		}
		select {
		case <-ctx.Done():
			return Cancelled
		case <-deadline.C:
			return Unavailable
		case <-poll.C:
		}
	}
}

// ReadPublishedSession 只读取调用方指定的已有文档；它不创建目录，也不采用或覆盖本机身份。
func ReadPublishedSession(path string) (*SavedSession, error) {
	parent, ok := pathtrust.Parent(path)
	name, named := pathtrust.FileName(path)
	if !ok || !named {
		return nil, Invalid
	}
	data, err := NewFileSessionStorage(parent, NativeLayout).readPrivateWithTrust(name, maxSessionBytes, true)
	if err != nil || data == nil {
		return nil, err
	}
	return decodeCurrentSession(data)
}
