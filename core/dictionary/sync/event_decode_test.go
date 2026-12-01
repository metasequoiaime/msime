package sync

import (
	"errors"
	"testing"

	"msime/core/base/sjson"
)

func TestDecodeEventValidatesChainAndDecryptsPayload(t *testing.T) {
	key, _ := NewDataKey("0123456789abcdef0123456789abcdef", [32]byte{7})
	payload, err := sjson.Marshal(struct {
		Device string `json:"device"`
		Ack    uint64 `json:"ack"`
		Ops    []any  `json:"ops"`
	}{Device: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Ack: 2, Ops: []any{[]any{"quick", "q1", "合成", uint64(1024), true}}})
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
	decoded, err := DecodeEvent(event, 1, "head", &key)
	if err != nil || decoded.Payload.Device == "" || len(decoded.Payload.Ops) != 1 || decoded.Payload.Ops[0].HLC != 1024 {
		t.Fatalf("decoded=%#v err=%v", decoded, err)
	}
	if _, err := DecodeEvent(event, 2, "head", &key); !errors.Is(err, ErrEventChain) {
		t.Fatalf("chain error=%v", err)
	}
}

func TestDecodeEventAcceptsSealWithoutDataKey(t *testing.T) {
	event, err := EncodeEventBox(EventBox{Format: Format, Version: FormatVersion, Seq: 2, Prev: "head", At: 12, Type: "seal", Next: 1})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeEvent(event, 2, "head", nil)
	if err != nil || !decoded.Sealed {
		t.Fatalf("decoded=%#v err=%v", decoded, err)
	}
}
