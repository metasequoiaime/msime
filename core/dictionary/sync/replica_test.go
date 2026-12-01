package sync

import "testing"

func TestReplicaMergeAndDeviceAcknowledgement(t *testing.T) {
	key := WordKey{Kind: "pinyin", Code: "ni'hao", Word: "你好"}
	var replica Replica
	if !replica.Merge(Op{Key: key, Live: true, HLC: 1024}, "b", 1) || replica.Merge(Op{Key: key, Live: false, HLC: 1024}, "a", 2) {
		t.Fatal("LWW merge order differs")
	}
	replica.Saw("a", 3, 100, 99)
	if replica.Devices["a"].Ack != 2 || replica.Devices["a"].Seen != 100 {
		t.Fatalf("device = %#v", replica.Devices["a"])
	}
	replica.Retire("a")
	if !replica.Devices["a"].Retired {
		t.Fatal("device was not retired")
	}
}

func TestReplicaCollectsAcknowledgedTombstones(t *testing.T) {
	key := WordKey{Kind: "quick", Code: "q1", Word: "合成"}
	var replica Replica
	replica.Merge(Op{Key: key, Live: false, HLC: 1024}, "a", 1)
	replica.Saw("a", 2, 100, 1)
	replica.Collect(2)
	if len(replica.Entries) != 0 {
		t.Fatalf("tombstone retained: %#v", replica.Entries)
	}
}
