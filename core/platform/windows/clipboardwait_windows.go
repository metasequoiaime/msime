//go:build windows

package windows

import (
	syswindows "golang.org/x/sys/windows"
	"msime/core/edition"
	"time"
)

// WaitForClipboardHistoryChange 等待同版本 Server 的会话内事件；事件缺失时沿用 Rust 的文件轮询回退。
func WaitForClipboardHistoryChange(timeout time.Duration) bool {
	fallback := func() bool { time.Sleep(timeout); return false }
	identity, err := edition.WindowsPackageIdentity()
	if err != nil {
		return fallback()
	}
	name, err := syswindows.UTF16PtrFromString(identity.Named(`Local\MSIME.Client.ClipboardHistoryChanged`))
	if err != nil {
		return fallback()
	}
	handle, err := syswindows.OpenEvent(syswindows.SYNCHRONIZE, false, name)
	if err != nil {
		return fallback()
	}
	defer syswindows.CloseHandle(handle)
	result, err := syswindows.WaitForSingleObject(handle, uint32(min(timeout.Milliseconds(), int64(0xffffffff))))
	return err == nil && result == syswindows.WAIT_OBJECT_0
}
