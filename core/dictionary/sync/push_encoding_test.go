package sync

import "testing"

func TestEncodeOpsEventRoundTripsThroughDecodeEvent(t *testing.T) {
	key, _ := NewDataKey("0123456789abcdef0123456789abcdef", [32]byte{7})
	event, err := EncodeOpsEvent(0, 1, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", 12, key, EventDraft{
		Device: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		Ack:    7,
		Ops:    []Op{{Key: WordKey{Kind: "quick", Code: "q1", Word: "合成"}, HLC: 1024, Live: true}},
	}, make([]byte, nonceBytes))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeEvent(event, 1, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", &key)
	if err != nil || decoded.Payload.Device != "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" || decoded.Payload.Ack != 0 || len(decoded.Payload.Ops) != 1 {
		t.Fatalf("decoded=%#v err=%v", decoded, err)
	}
}

func TestEncodeSealEventHasNoEncryptedPayload(t *testing.T) {
	event, err := EncodeSealEvent(1, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", 12, 1)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeEvent(event, 1, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", nil)
	if err != nil || !decoded.Sealed {
		t.Fatalf("decoded=%#v err=%v", decoded, err)
	}
}
