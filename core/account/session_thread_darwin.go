package account

import (
	"sync"

	"github.com/ebitengine/purego"
)

// pthread_self 的句柄只用于当前进程内的持锁登记，不跨线程或跨进程传给宿主。
var sessionPthreadSelf = sync.OnceValues(func() (func() uintptr, error) {
	symbol, err := purego.Dlsym(purego.RTLD_DEFAULT, "pthread_self")
	if err != nil {
		return nil, Unavailable
	}
	var self func() uintptr
	purego.RegisterFunc(&self, symbol)
	return self, nil
})

func sessionThreadID() (uint64, error) {
	self, err := sessionPthreadSelf()
	if err != nil {
		return 0, err
	}
	return uint64(self()), nil
}
