package sync

import (
	"bytes"
	"testing"
)

func TestStateFileUpdatesMutableFieldsAndPreservesLedger(t *testing.T) {
	data := []byte(`{"format":1,"device":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","clock":0,"ledger":{"epoch":0,"seq":3,"head":"head","events":1,"bytes":64,"sealed":null,"key_id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","generation":0,"lineage":"cccccccccccccccccccccccccccccccc","replica":{"writers":[],"devices":[],"entries":[]}},"outbox":[],"applied":null,"unappliable":[],"acked":0,"retire":[],"keys":[],"guard":null,"cleanup":[],"last_event_at":0,"skew":false,"schedule":{}}`)
	file, err := LoadStateFile(data)
	if err != nil {
		t.Fatal(err)
	}
	key := WordKey{Kind: "quick", Code: "q1", Word: "合成"}
	state := file.Capture
	state.Joined = true
	state.Applied = map[WordKey]struct{}{key: {}}
	state.Outbox = map[WordKey]Pending{key: {Live: true, HLC: 1024}}
	state.Clock.Last = 1024
	if err := file.Update(state); err != nil {
		t.Fatal(err)
	}
	encoded, err := file.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(encoded, []byte(`"seq":3`)) || !bytes.Contains(encoded, []byte(`"hlc":1024`)) || !bytes.Contains(encoded, []byte(`"applied":[["quick","q1","合成"]]`)) {
		t.Fatalf("encoded=%s", encoded)
	}
}
