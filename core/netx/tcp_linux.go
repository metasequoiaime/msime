package netx

import (
	"context"
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

func configureTCP(dialer *net.Dialer) {
	// 与原 hyper-util Linux/Android 默认值一致；不改变其他 core 或进程的 socket。
	dialer.ControlContext = func(_ context.Context, _, _ string, raw syscall.RawConn) error {
		// 原 hyper-util 对不支持该选项的内核只记录警告，不拒绝连接。
		return raw.Control(func(socket uintptr) {
			_ = unix.SetsockoptInt(int(socket), unix.IPPROTO_TCP, unix.TCP_USER_TIMEOUT, 30_000)
		})
	}
}
