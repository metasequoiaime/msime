package sync

import (
	"bytes"
	"testing"
)

func TestEventAndCheckpointAADMatchProtocolLabels(t *testing.T) {
	if got, want := string(EventAAD(7, "head", 12, "key")), "msime-dictionary-v1-event\x007\x00head\x0012\x00key"; got != want {
		t.Fatalf("event AAD=%q want=%q", got, want)
	}
	header := CheckpointHeader{Epoch: 2, Seq: 7, Head: "head", Generation: 3, Lineage: "lineage", KeyID: "key"}
	if got, want := string(CheckpointAAD(header)), "msime-dictionary-v1-checkpoint\x002\x007\x00head\x003\x00lineage\x00key"; got != want {
		t.Fatalf("checkpoint AAD=%q want=%q", got, want)
	}
}

func TestEncodeEventAndCheckpointPreserveRustFieldOrder(t *testing.T) {
	event, err := EncodeEventBox(EventBox{Format: Format, Version: 1, Seq: 7, Prev: "head", At: 12, Type: "ops", KeyID: "key", Box: "sealed"})
	if err != nil || !bytes.Equal(event, []byte(`{"format":"msime-dictionary","version":1,"seq":7,"prev":"head","at":12,"type":"ops","key_id":"key","box":"sealed"}`)) {
		t.Fatalf("event=%s err=%v", event, err)
	}
	checkpoint, err := EncodeCheckpointBox(CheckpointBox{Format: Format, Version: 1, Epoch: 2, Seq: 7, Head: "head", Generation: 3, Lineage: "lineage", KeyID: "key", Box: "sealed"})
	if err != nil || !bytes.Equal(checkpoint, []byte(`{"format":"msime-dictionary","version":1,"epoch":2,"seq":7,"head":"head","generation":3,"lineage":"lineage","key_id":"key","box":"sealed"}`)) {
		t.Fatalf("checkpoint=%s err=%v", checkpoint, err)
	}
}
