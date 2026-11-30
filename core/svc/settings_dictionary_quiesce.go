package svc

import (
	"encoding/json"
	"sync"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/dictionary/quiesce"
)

// 这里是 QuiescedHosts 的 Go 移植（crates/client-services/src/dictionary/quiesce.rs:304-389，不含需要 Engine 维护锁的那部分）：设置页的一次写动作期间让输入宿主放开词库，它可能包含多个请求（大文件分批导入），租约在第一次遇到词库忙时挂上并一直留到动作结束，每个后续请求之前续期，这样长的导入不会活过自己的过期时间；一个请求本身跑得比租约还长时，执行期间也定期续期（#9918）。

const (
	// settingsDictionaryRenewInterval 是一个请求执行期间续租的间隔，取租约时长的三分之一：一次续写失败，租约过期前还有两次机会（RENEW_INTERVAL，quiesce.rs:31）。
	settingsDictionaryRenewInterval = 10 * time.Second
	// settingsDictionaryBusy 是宿主在一个输入会话占着词库时给出的原因（quiesce.rs:35）。
	settingsDictionaryBusy = quiesce.Busy
)

// dictionaryRelease 是一次维护的放开：Linux 和 macOS 是租约；Windows 是 Server 自己的放开加上同一份租约（server::WindowsRelease，quiesce.rs:459-509）。
type dictionaryRelease interface {
	// publish 续期放开；租约和 Server 的放开都有 30 秒上限。
	publish() error
	// askServerAgain 只再问一次 Server：重试间隙重新建起的会话要再叫一次才放开（quiesce.rs:501-504）。
	askServerAgain() error
	// release 撤销放开，让宿主重建会话（Drop for WindowsRelease / Lease）。
	release()
}

// dictionaryHosts 是一次设置页动作的放开状态：宿主第一次拒绝后挂上，之后每次请求之前续期。
type dictionaryHosts struct {
	// userData 是租约所在的用户数据目录；空表示没有可用的目录，那时只会尝试一次并原样返回词库忙。
	userData   string
	announce   func()
	release    dictionaryRelease
	renewEvery time.Duration
}

// newDictionaryHosts 是 QuiescedHosts::new（quiesce.rs:315-322）：只有绝对的 user_data 才写租约。
func newDictionaryHosts(userData string, announce func()) *dictionaryHosts {
	if userData != "" && !pathtrust.IsAbs(userData) {
		userData = ""
	}
	return &dictionaryHosts{userData: userData, announce: announce, renewEvery: settingsDictionaryRenewInterval}
}

// run 是 QuiescedHosts::run_within（quiesce.rs:332-389）：跑一次 attempt，只有失败原因是词库忙时才请宿主放开并重试，直到通过或预算用完；别的原因是关于请求本身的，原样返回。已经完成的写不会被重放，因为只有锁忙才重试。
func (hosts *dictionaryHosts) run(attempt func() (json.RawMessage, string)) (json.RawMessage, string) {
	if hosts.release != nil {
		// 续不上的租约仍到原来的过期时间为止，宿主在那个时间之后重建会话会让下面的 attempt 遇到词库忙，和别的忙一样重试。
		_ = hosts.release.publish()
	}
	value, reason := hosts.attemptUnderLease(attempt)
	if reason != settingsDictionaryBusy {
		return value, reason
	}
	if hosts.userData == "" {
		return value, reason
	}
	if hosts.release == nil {
		release, err := settingsDictionaryAcquireRelease(hosts.userData)
		if err != nil {
			return value, reason
		}
		hosts.release = release
		// 通知只在租约第一次挂上之后发一次，能直接告知的宿主（macOS 输入法）于是立刻放开，不必等自己的定时器。
		if hosts.announce != nil {
			hosts.announce()
		}
	}
	deadline := time.Now().Add(quiesce.RetryBudget)
	for reason == settingsDictionaryBusy && time.Now().Before(deadline) {
		time.Sleep(quiesce.RetryInterval)
		_ = hosts.release.askServerAgain()
		value, reason = hosts.attemptUnderLease(attempt)
	}
	return value, reason
}

// close 撤销放开：Rust 里这是 QuiescedHosts 被 drop（quiesce.rs:358-369）。
func (hosts *dictionaryHosts) close() {
	if hosts.release == nil {
		return
	}
	hosts.release.release()
	hosts.release = nil
}

// attemptUnderLease 是 attempt_under_lease（quiesce.rs:391-414）：有租约时另起一个协程，每隔 renewEvery 续一次，attempt 返回（或 panic）就停。
func (hosts *dictionaryHosts) attemptUnderLease(attempt func() (json.RawMessage, string)) (value json.RawMessage, reason string) {
	release := hosts.release
	if release == nil {
		return attempt()
	}
	done := make(chan struct{})
	var renewing sync.WaitGroup
	renewing.Add(1)
	go func() {
		defer renewing.Done()
		ticker := time.NewTicker(hosts.renewEvery)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				// 续不上时租约仍到原来的过期时间为止，和请求之间续期失败一样处理。
				_ = release.publish()
			}
		}
	}()
	defer func() {
		close(done)
		renewing.Wait()
	}()
	return attempt()
}
