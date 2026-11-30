package storage

import (
	"errors"
	"syscall"
	"testing"
	"time"
)

// The retry loop runs on every platform: failures carry Windows error numbers and the waits are recorded instead of slept.
func TestTransientReplaceFailuresAreRetriedUntilTheReplaceSucceeds(t *testing.T) {
	attempts := 0
	var waits []time.Duration
	err := retryTransientReplace(func() error {
		attempts++
		switch attempts {
		case 1:
			return syscall.Errno(32)
		case 2:
			return syscall.Errno(5)
		case 3:
			return syscall.Errno(33)
		}
		return nil
	}, func(delay time.Duration) { waits = append(waits, delay) })
	if err != nil || attempts != 4 {
		t.Fatalf("err %v after %d attempts", err, attempts)
	}
	want := []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 40 * time.Millisecond}
	if len(waits) != len(want) {
		t.Fatalf("waits %v", waits)
	}
	for i := range want {
		if waits[i] != want[i] {
			t.Fatalf("waits %v", waits)
		}
	}
}

func TestReplaceFailuresThatDoNotGoAwayFailAtOnce(t *testing.T) {
	// ERROR_FILE_NOT_FOUND, ERROR_DISK_FULL and an error without a system number.
	for _, failure := range []error{syscall.Errno(2), syscall.Errno(112), errors.New("synthetic failure")} {
		attempts, waits := 0, 0
		err := retryTransientReplace(func() error {
			attempts++
			return failure
		}, func(time.Duration) { waits++ })
		if err != failure || attempts != 1 || waits != 0 {
			t.Errorf("%v: err %v, %d attempts, %d waits", failure, err, attempts, waits)
		}
	}
}

func TestReplaceGivesUpAfterItsBudget(t *testing.T) {
	attempts := 0
	var waited time.Duration
	err := retryTransientReplace(func() error {
		attempts++
		return syscall.Errno(32)
	}, func(delay time.Duration) { waited += delay })
	if !errors.Is(err, syscall.Errno(32)) || attempts != 8 || waited != 950*time.Millisecond {
		t.Errorf("err %v, %d attempts, waited %v", err, attempts, waited)
	}
}
