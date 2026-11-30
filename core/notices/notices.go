// Package notices 持有 Go 服务路由共用的公告缓存。
package notices

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"msime/core/account"
	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const (
	CacheFile          = "notices.json"
	LockFile           = "notices.lock"
	MinRefreshInterval = time.Minute
	MaxCacheBytes      = 4 * 1024 * 1024
	MaxDismissed       = 200
)

var (
	ErrInvalid = errors.New("invalid notice input")
	ErrStorage = errors.New("notice storage is unavailable")
)

type cache struct {
	Feed          string           `json:"feed"`
	AttemptedAtMS uint64           `json:"attempted_at_unix_ms"`
	Items         []account.Notice `json:"items"`
	Dismissed     []string         `json:"dismissed"`
}

// Current 返回缓存的公告源，每分钟最多刷新一次。
func Current(directory string, channel account.NoticeChannel, platform string, now time.Time, fetch func() ([]account.Notice, error)) ([]account.Notice, error) {
	canonical, ok := canonicalPlatform(platform)
	if !ok || channel.String() == "" {
		return nil, ErrInvalid
	}
	lock, err := acquire(directory)
	if err != nil {
		return nil, ErrStorage
	}
	defer lock.Release()

	feed := channel.String() + "/" + canonical
	value := readCache(directory)
	feedChanged := value.Feed != feed
	if feedChanged {
		value.Feed = feed
		value.AttemptedAtMS = 0
		value.Items = nil
	}
	nowMS := unixMilliseconds(now)
	interval := uint64(MinRefreshInterval / time.Millisecond)
	fresh := !feedChanged && nowMS >= value.AttemptedAtMS && nowMS-value.AttemptedAtMS < interval
	if !fresh {
		value.AttemptedAtMS = nowMS
		if items, fetchErr := fetch(); fetchErr == nil {
			value.Items = validItems(items)
			ids := make(map[string]struct{}, len(value.Items))
			for _, item := range value.Items {
				ids[item.ID] = struct{}{}
			}
			filtered := value.Dismissed[:0]
			for _, id := range value.Dismissed {
				if _, exists := ids[id]; exists {
					filtered = append(filtered, id)
				}
			}
			value.Dismissed = filtered
		}
		if err := writeCache(directory, value); err != nil {
			return nil, ErrStorage
		}
	}
	shown := make([]account.Notice, 0, len(value.Items))
	for _, item := range value.Items {
		if !contains(value.Dismissed, item.ID) {
			shown = append(shown, item)
		}
	}
	return shown, nil
}

// Dismiss 把公告 ID 写入 Current 使用的同一份缓存。
func Dismiss(directory, id string) error {
	if !pathtrust.IsAbs(directory) || !validID(id) {
		if !pathtrust.IsAbs(directory) {
			return ErrStorage
		}
		return ErrInvalid
	}
	lock, err := acquire(directory)
	if err != nil {
		return ErrStorage
	}
	defer lock.Release()
	value := readCache(directory)
	if contains(value.Dismissed, id) {
		return nil
	}
	value.Dismissed = append(value.Dismissed, id)
	if len(value.Dismissed) > MaxDismissed {
		value.Dismissed = value.Dismissed[len(value.Dismissed)-MaxDismissed:]
	}
	if err := writeCache(directory, value); err != nil {
		return ErrStorage
	}
	return nil
}

func acquire(directory string) (*filelock.Scoped, error) {
	if !pathtrust.IsAbs(directory) {
		return nil, ErrStorage
	}
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return nil, ErrStorage
	}
	file, err := storage.OpenPrivateLockFile(filepath.Join(directory, LockFile))
	if err != nil {
		return nil, ErrStorage
	}
	lock, err := filelock.Exclusive(file)
	if err != nil {
		return nil, ErrStorage
	}
	return lock, nil
}

func readCache(directory string) cache {
	value := cache{Items: []account.Notice{}, Dismissed: []string{}}
	file, err := storage.OpenPrivateFileIn(filepath.Join(directory, CacheFile))
	if errors.Is(err, fs.ErrNotExist) || err != nil {
		return value
	}
	data, err := boundedio.ReadBoundedFile(file, MaxCacheBytes, func() error { return errors.New("notice cache too large") })
	_ = file.Close()
	if err != nil || sjson.Unmarshal(data, &value) != nil {
		return cache{Items: []account.Notice{}, Dismissed: []string{}}
	}
	value.Items = validItems(value.Items)
	value.Dismissed = validDismissed(value.Dismissed)
	return value
}

func writeCache(directory string, value cache) error {
	data, err := sjson.Marshal(value)
	if err != nil || storage.ReplacePrivateFile(filepath.Join(directory, CacheFile), data) != nil {
		return ErrStorage
	}
	return nil
}

func validItems(items []account.Notice) []account.Notice {
	valid := make([]account.Notice, 0, min(len(items), 20))
	for _, item := range items {
		if len(valid) == 20 {
			break
		}
		// account.Notices 对网络返回和缓存数据使用同一套边界校验。
		if account.ValidNotice(item) {
			if item.Targets == nil {
				item.Targets = []string{}
			}
			if item.Channels == nil {
				item.Channels = []string{}
			}
			valid = append(valid, item)
		}
	}
	return valid
}

func validDismissed(values []string) []string {
	valid := make([]string, 0, len(values))
	for _, value := range values {
		if validID(value) {
			valid = append(valid, value)
		}
	}
	if len(valid) > MaxDismissed {
		valid = valid[len(valid)-MaxDismissed:]
	}
	return valid
}

func validID(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for i := range value {
		b := value[i]
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == '_') {
			return false
		}
	}
	return true
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func canonicalPlatform(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "windows", "win":
		return "windows", true
	case "macos", "mac", "darwin":
		return "macos", true
	case "linux":
		return "linux", true
	case "android":
		return "android", true
	case "ios", "ipados":
		return "ios", true
	case "harmony", "harmonyos", "ohos":
		return "harmony", true
	default:
		return "", false
	}
}

func unixMilliseconds(now time.Time) uint64 {
	if now.Before(time.Unix(0, 0)) {
		return 0
	}
	return uint64(now.UnixNano() / int64(time.Millisecond))
}
