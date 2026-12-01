package sync

import "testing"

func TestProjectionCountsHandlesUnjoinedAndJoinedState(t *testing.T) {
	key := WordKey{Kind: "quick", Code: "q1", Word: "合成"}
	records := map[WordKey]Record{key: {Live: true, HLC: MinHLC, Device: "a"}}
	pending := map[WordKey]Pending{}
	if live, apply := ProjectionCounts(records, pending, nil, "a"); live != 1 || apply != 0 {
		t.Fatalf("unjoined counts = %d, %d", live, apply)
	}
	if live, apply := ProjectionCounts(records, pending, map[WordKey]struct{}{}, "a"); live != 1 || apply != 1 {
		t.Fatalf("joined counts = %d, %d", live, apply)
	}
	pending[key] = Pending{Live: false, HLC: MinHLC + 1}
	if live, apply := ProjectionCounts(records, pending, map[WordKey]struct{}{key: {}}, "a"); live != 1 || apply != 1 {
		t.Fatalf("pending deletion counts = %d, %d", live, apply)
	}
}
