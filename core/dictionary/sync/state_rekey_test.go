package sync

import (
	"strings"
	"testing"
)

func TestRekeyStateMovesLedgerToNewKeyAndRetiresDevice(t *testing.T) {
	oldKey, _ := NewDataKey(strings.Repeat("a", 32), [32]byte{1})
	newKey, _ := NewDataKey(strings.Repeat("b", 32), [32]byte{2})
	device := strings.Repeat("d", 32)
	stateBytes := []byte(`{"format":1,"device":"` + device + `","clock":1024,"ledger":{"epoch":1,"seq":4,"head":"` + strings.Repeat("c", 64) + `","events":1,"bytes":64,"sealed":null,"key_id":"` + oldKey.KeyID + `","generation":2,"lineage":"` + strings.Repeat("e", 32) + `","replica":{"writers":["` + device + `"],"devices":[["` + device + `",3,1760000000,false]],"entries":[["pinyin","ni'hao","你好",1024,0,4,true]]}},"outbox":[],"applied":[["pinyin","ni'hao","你好"]],"unappliable":[],"acked":0,"retire":[],"keys":[{"key_id":"` + oldKey.KeyID + `","event":"` + strings.Repeat("1", 64) + `","checkpoint":"` + strings.Repeat("2", 64) + `"}],"guard":null,"cleanup":[],"last_event_at":0,"skew":false,"schedule":{}}`)
	file, err := LoadStateFile(stateBytes)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.RekeyState(2, 5, strings.Repeat("f", 64), newKey, 3, strings.Repeat("a", 32), device); err != nil {
		t.Fatal(err)
	}
	data, err := file.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadStateFile(data)
	if err != nil || loaded.Capture.Epoch != 2 || loaded.Capture.Seq != 5 || loaded.Capture.KeyID != newKey.KeyID || !loaded.Capture.Replica.Devices[device].Retired {
		t.Fatalf("loaded=%#v err=%v", loaded, err)
	}
}
