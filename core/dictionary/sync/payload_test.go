package sync

import "testing"

func TestParsePayloadKeepsValidOperationsAndSkipsBadOnes(t *testing.T) {
	data := []byte(`{"device":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","ack":3,"ops":[["quick","q1","合成",1024,true],["pinyin","bad code","坏",1024,true]],"retire":["bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","bad","aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"]}`)
	payload, ok := ParsePayload(data)
	if !ok || payload.Device == "" || payload.Ack != 3 || len(payload.Ops) != 1 || len(payload.Retire) != 1 {
		t.Fatalf("payload = %#v, ok = %v", payload, ok)
	}
}

func TestParsePayloadEnforcesContainerLimits(t *testing.T) {
	for _, data := range []string{
		`{"device":"bad","ack":0,"ops":[]}`,
		`{"device":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","ack":0,"ops":null}`,
	} {
		if _, ok := ParsePayload([]byte(data)); ok {
			t.Fatalf("invalid payload accepted: %s", data)
		}
	}
}
