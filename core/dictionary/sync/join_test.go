package sync

import "testing"

func TestJoinLocalCapturesLocalWordsAndKeepsSharedWords(t *testing.T) {
	shared := WordKey{Kind: "quick", Code: "q1", Word: "共享"}
	local := WordKey{Kind: "quick", Code: "q2", Word: "本机"}
	state := CaptureState{Device: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Replica: Replica{Entries: map[WordKey]Record{shared: {Live: true, HLC: 1024, Device: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}}}
	captured, changed := JoinLocal(&state, map[WordKey]struct{}{shared: {}, local: {}}, 1000)
	if captured != 1 || !changed || !state.Joined || len(state.Applied) != 2 || !state.Outbox[local].Live {
		t.Fatalf("captured=%d changed=%v state=%#v", captured, changed, state)
	}
}

func TestRestoreLocalClearsGuardAndRemovesMissingWordsFromApplied(t *testing.T) {
	keep := WordKey{Kind: "quick", Code: "q1", Word: "保留"}
	missing := WordKey{Kind: "quick", Code: "q2", Word: "缺失"}
	state := CaptureState{Joined: true, Applied: map[WordKey]struct{}{keep: {}, missing: {}}, Guard: &DeletionGuard{Deletions: 2}}
	if !RestoreLocal(&state, map[WordKey]struct{}{keep: {}}) || state.Guard != nil {
		t.Fatalf("state=%#v", state)
	}
	if _, ok := state.Applied[missing]; ok {
		t.Fatalf("applied=%#v", state.Applied)
	}
}
