//go:build darwin

package macos_test

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/dictionary/quiesce"
	"msime/core/platform/macos"
)

// TestMacosWakeTheWatchWakesOnceWhenTheLeaseGoesUp polls a lease that turns live on the fourth read: wake runs once, and the watch returns after it.
func TestMacosWakeTheWatchWakesOnceWhenTheLeaseGoesUp(t *testing.T) {
	var reads, wakes atomic.Int32
	w := macos.LeaseWatch{
		Interval: time.Millisecond,
		Live: func(userData string, _ time.Time) bool {
			if userData != "/synthetic/user-data" {
				t.Errorf("read %q", userData)
			}
			return reads.Add(1) >= 4
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	w.WatchQuiesceLease(ctx, "/synthetic/user-data", func() { wakes.Add(1) })
	if ctx.Err() != nil {
		t.Fatal("the watch ran until its context ended")
	}
	if got := wakes.Load(); got != 1 {
		t.Errorf("%d wakes", got)
	}
	if got := reads.Load(); got != 4 {
		t.Errorf("%d reads", got)
	}
}

// TestMacosWakeTheWatchStopsWithItsCallWithoutALease ends with its context and never wakes when no lease goes up.
func TestMacosWakeTheWatchStopsWithItsCallWithoutALease(t *testing.T) {
	var wakes atomic.Int32
	w := macos.LeaseWatch{Interval: time.Millisecond, Live: func(string, time.Time) bool { return false }}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	w.WatchQuiesceLease(ctx, "/synthetic/user-data", func() { wakes.Add(1) })
	if wakes.Load() != 0 {
		t.Error("woke without a lease")
	}
}

// TestMacosWakeTheWatchReadsTheLeaseAsTheInputMethodDoes puts a real lease up in a temporary user data directory while the default watch runs, and expects one wake within a few polling intervals.
func TestMacosWakeTheWatchReadsTheLeaseAsTheInputMethodDoes(t *testing.T) {
	userData, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	woke := make(chan time.Time, 2)
	var done sync.WaitGroup
	done.Add(1)
	go func() {
		defer done.Done()
		macos.LeaseWatch{}.WatchQuiesceLease(ctx, userData, func() { woke <- time.Now() })
	}()
	time.Sleep(5 * macos.WakePollInterval)
	if len(woke) != 0 {
		t.Fatal("woke before the lease went up")
	}
	up := time.Now()
	lease, err := quiesce.Acquire(userData)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()
	select {
	case at := <-woke:
		// The bound is generous for a loaded machine; the interval is what the watch adds.
		if late := at.Sub(up); late > time.Second {
			t.Errorf("woke %v after the lease went up", late)
		}
	case <-ctx.Done():
		t.Fatal("never woke")
	}
	done.Wait()
	if len(woke) != 0 {
		t.Error("woke twice")
	}
}
