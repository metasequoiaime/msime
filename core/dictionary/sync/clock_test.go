package sync

import "testing"

func TestClockTicksStrictlyAcrossWallClockRewinds(t *testing.T) {
	const now = uint64(1_790_000_000_000)
	var clock Clock
	first, ok := clock.Tick(now)
	if !ok {
		t.Fatal("first tick failed")
	}
	second, ok := clock.Tick(now)
	if !ok || second <= first {
		t.Fatalf("second tick = %d, ok = %v", second, ok)
	}
	third, ok := clock.Tick(now - 3_600_000)
	if !ok || third <= second {
		t.Fatalf("rewound tick = %d, ok = %v", third, ok)
	}
}

func TestClockObservesRemoteAndReportsSkew(t *testing.T) {
	const now = uint64(1_790_000_000_000)
	var clock Clock
	remote := (now + 5_000) << CounterBits
	if clock.Observe(remote, now) {
		t.Fatal("ordinary remote timestamp reported as skew")
	}
	local, ok := clock.Tick(now)
	if !ok || local <= remote {
		t.Fatalf("local timestamp = %d, ok = %v", local, ok)
	}
	future := (now + 2*SkewWarningMS) << CounterBits
	if !clock.Observe(future, now) {
		t.Fatal("far future timestamp did not report skew")
	}
}

func TestClockStopsAtHLCUpperBound(t *testing.T) {
	clock := Clock{Last: MaxHLC}
	if _, ok := clock.Tick(0); ok {
		t.Fatal("clock ticked after HLC exhaustion")
	}
}
