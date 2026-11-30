//go:build windows

package instance

import "syscall"

var allowSetForegroundWindow = syscall.NewLazyDLL("user32.dll").NewProc("AllowSetForegroundWindow")

// allowForeground lets process pid take the foreground: Windows only lets the process that has it give it away, so the instance the user just started grants it to the one that will show the window.
func allowForeground(pid int) {
	if pid <= 0 || allowSetForegroundWindow.Find() != nil {
		return
	}
	_, _, _ = allowSetForegroundWindow.Call(uintptr(pid))
}
