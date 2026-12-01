package sync

import "testing"

func TestLoadCaptureStateLoadsLedgerSequenceAndLocalSets(t *testing.T) {
	data := []byte(`{"format":1,"device":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","clock":4096,"ledger":{"epoch":0,"seq":3,"head":"head","events":1,"bytes":64,"sealed":null,"key_id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","generation":0,"lineage":"cccccccccccccccccccccccccccccccc","replica":{"writers":["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"],"devices":[["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",2,10,false]],"entries":[["pinyin","ni'hao","你好",2048,0,3,true]]}},"outbox":[[["quick","q1","合成"],{"live":true,"hlc":4096}]],"applied":[["pinyin","ni'hao","你好"]],"unappliable":[],"acked":2,"retire":[],"keys":[],"guard":null,"cleanup":[],"last_event_at":0,"skew":false,"schedule":{}}`)
	state, err := LoadCaptureState(data)
	if err != nil || !state.Joined || state.Clock.Last != 4096 || len(state.Outbox) != 1 || len(state.Applied) != 1 {
		t.Fatalf("state=%#v err=%v", state, err)
	}
	key := WordKey{Kind: "pinyin", Code: "ni'hao", Word: "你好"}
	if state.Replica.Entries[key].Seq != 3 || state.Replica.Devices[state.Device].Ack != 2 {
		t.Fatalf("replica=%#v", state.Replica)
	}
}
