package sync

import "testing"

func TestValidHLCUsesRustBounds(t *testing.T) {
	for _, value := range []uint64{0, MinHLC - 1, MaxHLC + 1} {
		if ValidHLC(value) {
			t.Fatalf("HLC %d accepted", value)
		}
	}
	if !ValidHLC(MinHLC) || !ValidHLC(MaxHLC) {
		t.Fatal("valid HLC bounds rejected")
	}
}

func TestPendingWinsUsesTimestampDeviceAndLiveTieBreaks(t *testing.T) {
	if !PendingWins(Record{HLC: 10, Device: "b"}, Pending{HLC: 11}, "a") {
		t.Fatal("later HLC did not win")
	}
	if !PendingWins(Record{HLC: 10, Device: "a"}, Pending{HLC: 10}, "b") {
		t.Fatal("later device did not win")
	}
	if !PendingWins(Record{HLC: 10, Device: "a", Live: false}, Pending{HLC: 10, Live: true}, "a") {
		t.Fatal("live value did not win equal tie")
	}
	if PendingWins(Record{HLC: 10, Device: "b", Live: true}, Pending{HLC: 10, Live: false}, "a") {
		t.Fatal("older pending value won")
	}
}
