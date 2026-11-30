//go:build unix

package svc

import "msime/core/dictionary/quiesce"

// settingsDictionaryLeaseRelease 是 Lease 的放开（quiesce.rs:140-290）：Linux 和 macOS 的宿主在偏好定时器上看到租约就放开自己的会话。
type settingsDictionaryLeaseRelease struct {
	lease *quiesce.Lease
}

func (release settingsDictionaryLeaseRelease) publish() error { return release.lease.Publish() }

// askServerAgain 在 Linux 和 macOS 上没有对应的 Server，重试间隙只重试 attempt。
func (settingsDictionaryLeaseRelease) askServerAgain() error { return nil }

func (release settingsDictionaryLeaseRelease) release() { release.lease.Release() }

// settingsDictionaryAcquireRelease 写下租约并发布一次（Lease::acquire，quiesce.rs:155-174）。
func settingsDictionaryAcquireRelease(userData string) (dictionaryRelease, error) {
	lease, err := quiesce.Acquire(userData)
	if err != nil {
		return nil, err
	}
	return settingsDictionaryLeaseRelease{lease: lease}, nil
}
