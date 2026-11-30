//go:build windows

package svc

import (
	"errors"
	"sync"

	"msime/core/dictionary/quiesce"
	"msime/core/edition"
)

var errSettingsDictionaryNoEdition = errors.New("the package declares an edition this build does not know")

// settingsDictionaryWindowsRelease 是 Windows 上一次维护的放开（server::WindowsRelease，quiesce.rs:459-509）。Server 只能放开它自己进程里的会话；每个用着输入法的应用进程里，TIP 还从同一份 runtime-options.json 建了一个宿主会话，它同样以共享方式持有词库锁，所以这里同时写下 Linux 和 macOS 宿主看的那份租约，TIP 在偏好定时器上看到它就放开自己的宿主会话。只问 Server 时独占锁永远拿不到，设置页的新增、导入和清除学习数据都以 dictionary_busy 结束（#9434）。
type settingsDictionaryWindowsRelease struct {
	mu    sync.Mutex
	lease *quiesce.Lease
	pipe  string
}

func settingsDictionaryAcquireRelease(userData string) (dictionaryRelease, error) {
	// 租约写不下时照旧只问 Server：那只是回到以前的行为，不该因此连 Server 也不放开。
	lease, _ := quiesce.Acquire(userData)
	// 本进程所在安装包的版本（Server 目录里的 edition.json）。声明坏了时报错，而不是去叫 full 的 Server 放开会话。
	identity, err := edition.WindowsPackageIdentity()
	if err != nil {
		if lease != nil {
			lease.Release()
		}
		return nil, errSettingsDictionaryNoEdition
	}
	pipe := identity.PipeName(quiesce.PipeBaseName)
	if err := quiesce.Ask(pipe, quiesce.VerbQuiesce); err != nil {
		if lease != nil {
			lease.Release()
		}
		return nil, err
	}
	return &settingsDictionaryWindowsRelease{lease: lease, pipe: pipe}, nil
}

func (release *settingsDictionaryWindowsRelease) publish() error {
	release.mu.Lock()
	defer release.mu.Unlock()
	var leaseErr error
	if release.lease != nil {
		leaseErr = release.lease.Publish()
	}
	serverErr := quiesce.Ask(release.pipe, quiesce.VerbQuiesce)
	if serverErr != nil {
		return serverErr
	}
	return leaseErr
}

func (release *settingsDictionaryWindowsRelease) askServerAgain() error {
	return quiesce.Ask(release.pipe, quiesce.VerbQuiesce)
}

func (release *settingsDictionaryWindowsRelease) release() {
	release.mu.Lock()
	defer release.mu.Unlock()
	// 字段按声明顺序放下：先撤租约，TIP 开始重建，再让 Server 恢复。不管发生过什么都要恢复：因为导入失败而一直少着会话，比失败本身更糟。
	if release.lease != nil {
		release.lease.Release()
		release.lease = nil
	}
	_ = quiesce.Ask(release.pipe, quiesce.VerbResume)
}
