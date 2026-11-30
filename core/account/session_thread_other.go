//go:build !linux && !darwin && !windows

package account

func sessionThreadID() (uint64, error) { return 0, Unavailable }
