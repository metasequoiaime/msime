package account

import "context"

// SessionStorage 由宿主或文件存储提供。共享存储每次访问都重读，写入与刷新期间使用同一把跨进程锁。
type SessionStorage interface {
	Load() (*SavedSession, error)
	Save(SavedSession) error
	Clear() error
	LoadClipboardKeystore() (*string, error)
	SaveClipboardKeystore(string) error
	SharedAcrossProcesses() bool
	WithRefreshLock(context.Context, func() error) error
}
