//go:build darwin

package macos

import (
	"context"
	"time"

	"msime/core/dictionary/quiesce"
)

// WakePollInterval is how often WatchQuiesceLease reads the lease. The Rust settings host announced from inside its own call, right after it wrote the lease (QuiescedHosts::run_within, crates/client-services/src/dictionary/quiesce.rs:345-352); the Go core cannot be called back from inside the Rust call (dictionary_settings_announcing, crates/host-api/src/dispatch/ext/dictionary.rs:117), so it reads the lease while the call runs and posts up to this much later. The input method notices the lease on its own timer as well; the notification only shortens that wait.
const WakePollInterval = 10 * time.Millisecond

// LeaseWatch is how WatchQuiesceLease reads the lease and the clock; tests replace both.
type LeaseWatch struct {
	// Live reports whether the lease below a user data directory is live at a time; quiesce.Live when nil.
	Live func(userData string, now time.Time) bool
	// Now is the clock; time.Now when nil.
	Now func() time.Time
	// Interval is the polling interval; WakePollInterval when zero.
	Interval time.Duration
}

// WatchQuiesceLease reads the quiesce lease below userData every w.Interval until ctx ends, and calls wake once, the first time the lease is live, as QuiescedHosts announces once per call (quiesce.rs:345-352). It returns when ctx ends or once wake has returned. The lease is read the way the input method reads it (quiesce.Live), so wake runs only while the lease asks the input method to let go; a lease that went up and down between two reads is not announced, which the input method does not need either, since it lets go only while the lease is live.
func (w LeaseWatch) WatchQuiesceLease(ctx context.Context, userData string, wake func()) {
	live := w.Live
	if live == nil {
		live = quiesce.Live
	}
	now := w.Now
	if now == nil {
		now = time.Now
	}
	interval := w.Interval
	if interval <= 0 {
		interval = WakePollInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if live(userData, now()) {
			wake()
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
