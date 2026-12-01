package sync

import "testing"

type localApplyFake struct {
	outcomes []LocalOutcome
	calls    int
}

func (fake *localApplyFake) Words() (map[WordKey]struct{}, error) { return nil, nil }
func (fake *localApplyFake) Apply(changes []LocalChange) ([]LocalOutcome, error) {
	fake.calls++
	return fake.outcomes[:len(changes)], nil
}
func (fake *localApplyFake) Release() {}

func TestPendingApplyGeneratesStableRequestIDAndApplyRemoteUpdatesApplied(t *testing.T) {
	key := WordKey{Kind: "quick", Code: "q1", Word: "远端"}
	state := CaptureState{Joined: true, Device: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Applied: map[WordKey]struct{}{}, Replica: Replica{Entries: map[WordKey]Record{key: {Live: true, HLC: 1024, Device: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}}, Outbox: map[WordKey]Pending{}, Unappliable: map[WordKey]SharedVersion{}}
	changes := PendingApply(state)
	if len(changes) != 1 || changes[0].RequestID == "" || !changes[0].Live {
		t.Fatalf("changes = %#v", changes)
	}
	fake := &localApplyFake{outcomes: []LocalOutcome{LocalOutcomeApplied}}
	applied, deferred, err := ApplyRemote(&state, fake)
	if err != nil || deferred || applied != 1 {
		t.Fatalf("result = %d/%v/%v", applied, deferred, err)
	}
	if _, ok := state.Applied[key]; !ok || len(PendingApply(state)) != 0 {
		t.Fatalf("state after apply = %#v", state)
	}
}

func TestPendingApplyUsesWinningLocalOutboxVersion(t *testing.T) {
	key := WordKey{Kind: "quick", Code: "q1", Word: "本机"}
	state := CaptureState{
		Joined:      true,
		Device:      "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Applied:     map[WordKey]struct{}{},
		Replica:     Replica{Entries: map[WordKey]Record{key: {Live: false, HLC: 1024, Device: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}},
		Outbox:      map[WordKey]Pending{key: {Live: true, HLC: 2048}},
		Unappliable: map[WordKey]SharedVersion{},
	}
	changes := PendingApply(state)
	if len(changes) != 1 || changes[0].HLC != 2048 {
		t.Fatalf("changes = %#v", changes)
	}
	if changes[0].RequestID == requestID(key, true, 1024, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb") {
		t.Fatal("request ID used the losing replica version")
	}
}

func TestApplyRemoteInitializesApplyMaps(t *testing.T) {
	key := WordKey{Kind: "quick", Code: "q1", Word: "远端"}
	state := CaptureState{Joined: true, Replica: Replica{Entries: map[WordKey]Record{key: {Live: true, HLC: 1024, Device: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}}}
	fake := &localApplyFake{outcomes: []LocalOutcome{LocalOutcomeApplied}}
	if _, _, err := ApplyRemote(&state, fake); err != nil {
		t.Fatalf("ApplyRemote error = %v", err)
	}
	if _, ok := state.Applied[key]; !ok {
		t.Fatalf("applied = %#v", state.Applied)
	}
}
