package sync

import (
	"encoding/json"
	"testing"
)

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

func TestEffectiveLiveHandlesMissingRecordsAndPendingWins(t *testing.T) {
	if !EffectiveLive(Record{}, false, Pending{Live: true}, true, "device") {
		t.Fatal("a pending addition did not create a live word")
	}
	if !EffectiveLive(Record{Live: true, HLC: MinHLC, Device: "b"}, true, Pending{Live: false, HLC: MinHLC}, true, "a") {
		t.Fatal("a losing pending deletion changed the live state")
	}
	if EffectiveLive(Record{Live: true, HLC: MinHLC, Device: "a"}, true, Pending{Live: false, HLC: MinHLC + 1}, true, "a") {
		t.Fatal("newer pending deletion did not win")
	}
}

func TestParseOutboxAndAppliedUseSharedWordRules(t *testing.T) {
	pairs := [][]json.RawMessage{{
		json.RawMessage(`["quick","q1","合成"]`),
		json.RawMessage(`{"live":true,"hlc":1024}`),
	}}
	outbox, ok := ParseOutbox(pairs)
	if !ok || len(outbox) != 1 {
		t.Fatalf("outbox = %#v, ok = %v", outbox, ok)
	}
	var tuple []json.RawMessage
	if err := json.Unmarshal(pairs[0][0], &tuple); err != nil {
		t.Fatal(err)
	}
	applied, ok := ParseApplied([][]json.RawMessage{tuple})
	if !ok || len(applied) != 1 {
		t.Fatalf("applied = %#v, ok = %v", applied, ok)
	}
	if _, ok := ParseOutbox([][]json.RawMessage{{json.RawMessage(`["quick","q1","合成"]`), json.RawMessage(`{"live":true,"hlc":1024,"extra":true}`)}}); ok {
		t.Fatal("unknown pending field accepted")
	}
}
