package sync

import "testing"

type localRunFake struct {
	words   map[WordKey]struct{}
	changes []LocalChange
}

func (fake *localRunFake) Words() (map[WordKey]struct{}, error) { return fake.words, nil }
func (fake *localRunFake) Apply(changes []LocalChange) ([]LocalOutcome, error) {
	fake.changes = append(fake.changes, changes...)
	result := make([]LocalOutcome, len(changes))
	return result, nil
}
func (fake *localRunFake) Release() {}

func TestRunLocalJoinsAndAppliesRemoteChangesInOneRound(t *testing.T) {
	localKey := WordKey{Kind: "quick", Code: "q1", Word: "本机"}
	remoteKey := WordKey{Kind: "quick", Code: "q2", Word: "远端"}
	fake := &localRunFake{words: map[WordKey]struct{}{localKey: {}}}
	state := CaptureState{Device: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Replica: Replica{Entries: map[WordKey]Record{remoteKey: {Live: true, HLC: 1024, Device: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}}}
	report, err := RunLocal(&state, fake, LocalRunOptions{NowMS: 1000})
	if err != nil || report.Captured != 1 || report.Applied != 1 || !state.Joined || len(fake.changes) != 1 || fake.changes[0].Key != remoteKey {
		t.Fatalf("report=%#v state=%#v changes=%#v err=%v", report, state, fake.changes, err)
	}
}
