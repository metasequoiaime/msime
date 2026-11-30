package account

import (
	"context"
	"runtime"
	"sync"
)

// HostStoreLocks 在宿主锁外补进程内互斥；按线程登记整个 store，跨槽嵌套也必须立即拒绝。
type HostStoreLocks struct {
	once      sync.Once
	account   chan struct{}
	anonymous chan struct{}
	mu        sync.Mutex
	held      map[uint64]bool
}

func NewHostStoreLocks() *HostStoreLocks { return &HostStoreLocks{} }

func (locks *HostStoreLocks) withRefreshLock(ctx context.Context, backend SessionStoreBackend, slot HostSessionSlot, body func() error) error {
	locks.once.Do(func() {
		locks.account = make(chan struct{}, 1)
		locks.anonymous = make(chan struct{}, 1)
		locks.held = make(map[uint64]bool)
	})
	// 宿主 ABI 要求拿锁与解锁发生在同一线程；整个作用域固定线程也让嵌套登记可靠。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	thread, err := sessionThreadID()
	if err != nil {
		return err
	}
	locks.mu.Lock()
	if locks.held[thread] {
		locks.mu.Unlock()
		return Unavailable
	}
	locks.held[thread] = true
	locks.mu.Unlock()
	defer func() {
		locks.mu.Lock()
		delete(locks.held, thread)
		locks.mu.Unlock()
	}()
	if ctx.Err() != nil {
		return Cancelled
	}
	process := locks.account
	if slot == AnonymousSlot {
		process = locks.anonymous
	}
	select {
	case process <- struct{}{}:
		defer func() { <-process }()
	case <-ctx.Done():
		return Cancelled
	}
	if backend.SharedAcrossProcesses() {
		item := slot.item()
		token, err := backend.Lock(item, refreshLockTimeout)
		if err != nil {
			return err
		}
		defer backend.Unlock(item, token)
	}
	if ctx.Err() != nil {
		return Cancelled
	}
	return body()
}
