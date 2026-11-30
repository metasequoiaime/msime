package account

import "golang.org/x/sys/windows"

func sessionThreadID() (uint64, error) { return uint64(windows.GetCurrentThreadId()), nil }
