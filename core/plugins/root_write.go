package plugins

import (
	"errors"
	"sync"

	"msime/core/base/filelock"
	"msime/core/base/storage"
)

const PacksLockFile = "packs.lock"

var rootWrites sync.Mutex

// RootWrite 持有进程锁、跨进程 packs.lock 和已打开的根目录；不得复制，调用方不能再次取得同一套锁。
type RootWrite struct {
	Directory *storage.Directory
	guard     *filelock.Scoped
	once      sync.Once
	err       error
}

// LockRootWrite 只锁现有根目录，不创建根目录或清扫残留；安装、授权和运行时写回共用此入口。
func LockRootWrite(root string) (*RootWrite, error) {
	rootWrites.Lock()
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		rootWrites.Unlock()
		return nil, err
	}
	file, err := directory.OpenLockFile(PacksLockFile)
	if err != nil {
		directory.Close()
		rootWrites.Unlock()
		return nil, err
	}
	guard, err := filelock.Exclusive(file)
	if err != nil {
		directory.Close()
		rootWrites.Unlock()
		return nil, err
	}
	return &RootWrite{Directory: directory, guard: guard}, nil
}

// Close 按原顺序释放文件锁、目录和进程锁；允许重复调用。
func (write *RootWrite) Close() error {
	write.once.Do(func() {
		write.err = errors.Join(write.guard.Release(), write.Directory.Close())
		rootWrites.Unlock()
	})
	return write.err
}
