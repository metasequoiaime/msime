package sync

import "testing"

type networkRunRemoteFake struct {
	files   map[string][]byte
	created []string
}

func (fake *networkRunRemoteFake) Get(path string, _ int64) ([]byte, error) {
	return fake.files[path], nil
}
func (fake *networkRunRemoteFake) Create(path string, body []byte) (bool, error) {
	fake.created = append(fake.created, path)
	fake.files[path] = body
	return true, nil
}

func TestRunNetworkPullsAppliesAndPublishes(t *testing.T) {
	key, _ := NewDataKey("0123456789abcdef0123456789abcdef", [32]byte{7})
	word := WordKey{Kind: "quick", Code: "q1", Word: "本机"}
	local := &localRunFake{words: map[WordKey]struct{}{word: {}}}
	remote := &networkRunRemoteFake{files: map[string][]byte{}}
	state := &CaptureState{Joined: true, Epoch: 0, Head: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Device: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", KeyID: key.KeyID, Keys: map[string]DataKey{key.KeyID: key}, Outbox: map[WordKey]Pending{word: {Live: true, HLC: 1024}}, Applied: map[WordKey]struct{}{}, Replica: Replica{Entries: map[WordKey]Record{}}}
	report, err := RunNetwork(state, local, remote, 12_000, make([]byte, nonceBytes))
	if err != nil || report.PublishedOps != 1 || len(remote.created) != 1 || state.Seq != 1 || len(state.Outbox) != 0 {
		t.Fatalf("report=%#v state=%#v created=%#v err=%v", report, state, remote.created, err)
	}
}
