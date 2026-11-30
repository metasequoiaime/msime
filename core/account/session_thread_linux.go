package account

import "golang.org/x/sys/unix"

func sessionThreadID() (uint64, error) { return uint64(unix.Gettid()), nil }
