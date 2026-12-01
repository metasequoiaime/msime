package sync

import (
	"testing"

	"msime/core/base/sjson"
)

type pullRemoteFake struct{ files map[string][]byte }

func (fake pullRemoteFake) Get(path string, _ int64) ([]byte, error) { return fake.files[path], nil }

func TestPullEventsVerifiesChainAndMergesDecodedOperations(t *testing.T) {
	key, _ := NewDataKey("0123456789abcdef0123456789abcdef", [32]byte{7})
	payload, err := sjson.Marshal(struct {
		Device string `json:"device"`
		Ack    uint64 `json:"ack"`
		Ops    []any  `json:"ops"`
	}{Device: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Ack: 0, Ops: []any{[]any{"quick", "q1", "合成", uint64(1024), true}}})
	if err != nil {
		t.Fatal(err)
	}
	boxed, err := key.Seal(CryptoEvent, payload, EventAAD(1, "head", 12, key.KeyID), make([]byte, nonceBytes))
	if err != nil {
		t.Fatal(err)
	}
	event, err := EncodeEventBox(EventBox{Format: Format, Version: FormatVersion, Seq: 1, Prev: "head", At: 12, Type: "ops", KeyID: key.KeyID, Box: boxed})
	if err != nil {
		t.Fatal(err)
	}
	keyMap := map[string]*DataKey{key.KeyID: &key}
	replica := Replica{}
	result, err := PullEvents(pullRemoteFake{files: map[string][]byte{EventPath(0, 1): event}}, 0, 0, "head", keyMap, &replica)
	if err != nil || result.Events != 1 || result.NextHead != HashHex(event) || replica.LiveCount() != 1 {
		t.Fatalf("result=%#v replica=%#v err=%v", result, replica, err)
	}
}

func TestPullEventsStopsAtSeal(t *testing.T) {
	event, err := EncodeEventBox(EventBox{Format: Format, Version: FormatVersion, Seq: 1, Prev: "head", At: 12, Type: "seal", Next: 1})
	if err != nil {
		t.Fatal(err)
	}
	result, err := PullEvents(pullRemoteFake{files: map[string][]byte{EventPath(0, 1): event}}, 0, 0, "head", nil, &Replica{})
	if err != nil || !result.Sealed || result.Events != 0 {
		t.Fatalf("result=%#v err=%v", result, err)
	}
}
