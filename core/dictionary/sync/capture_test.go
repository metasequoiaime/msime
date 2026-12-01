package sync

import "testing"

func TestCaptureLocalRecordsAdditionsAndDeletions(t *testing.T) {
	add := WordKey{Kind: "quick", Code: "q1", Word: "新增"}
	remove := WordKey{Kind: "quick", Code: "q2", Word: "删除"}
	state := CaptureState{Joined: true, Device: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Applied: map[WordKey]struct{}{remove: {}}, Replica: Replica{Entries: map[WordKey]Record{remove: {Live: true, HLC: 1024, Device: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}, Devices: map[string]DeviceInfo{}}, Outbox: map[WordKey]Pending{}}
	captured, changed := CaptureLocal(&state, map[WordKey]struct{}{add: {}}, 1_000, false)
	if captured != 2 || !changed || !state.Outbox[add].Live || state.Outbox[remove].Live || len(state.Applied) != 1 {
		t.Fatalf("state = %#v, captured=%d, changed=%v", state, captured, changed)
	}
}

func TestCaptureLocalGuardsMassDeletionUntilConfirmed(t *testing.T) {
	words := make(map[WordKey]struct{})
	applied := make(map[WordKey]struct{})
	records := make(map[WordKey]Record)
	for index := 0; index < MassDeleteMin*2; index++ {
		key := WordKey{Kind: "quick", Code: "q1", Word: string(rune('a' + index))}
		applied[key] = struct{}{}
		records[key] = Record{Live: true, HLC: 1024, Device: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
	}
	state := CaptureState{Joined: true, Device: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Applied: applied, Replica: Replica{Entries: records, Devices: map[string]DeviceInfo{}}, Outbox: map[WordKey]Pending{}}
	captured, _ := CaptureLocal(&state, words, 1_000, false)
	if captured != 0 || state.Guard == nil || state.Guard.Deletions != MassDeleteMin*2 {
		t.Fatalf("guard = %#v, captured=%d", state.Guard, captured)
	}
	if captured, _ := CaptureLocal(&state, words, 2_000, true); captured != MassDeleteMin*2 || state.Guard != nil {
		t.Fatalf("confirmed capture = %d guard=%#v", captured, state.Guard)
	}
}
