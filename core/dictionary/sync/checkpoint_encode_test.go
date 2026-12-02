package sync

import (
	"strings"
	"testing"
)

func TestEncodeReplicaCheckpointProducesValidatedEncryptedBox(t *testing.T) {
	key, ok := NewDataKey(strings.Repeat("a", 32), [32]byte{7})
	if !ok {
		t.Fatal("key creation failed")
	}
	state := CheckpointState{
		Epoch: 2, Seq: 9, Head: strings.Repeat("b", 64), Generation: 3, Lineage: strings.Repeat("c", 32), Key: key,
		Replica: Replica{
			Entries: map[WordKey]Record{{Kind: "pinyin", Code: "ni'hao", Word: "你好"}: {Live: true, HLC: 1024, Device: strings.Repeat("d", 32), Seq: 9}},
			Devices: map[string]DeviceInfo{strings.Repeat("d", 32): {Ack: 8, Seen: 1760000000}},
		},
	}
	data, err := EncodeReplicaCheckpoint(state, []byte(strings.Repeat("n", 24)))
	if err != nil {
		t.Fatal(err)
	}
	header, ok := ParseCheckpointHeader(data)
	if !ok || header.Epoch != 2 || header.Seq != 9 || header.KeyID != key.KeyID {
		t.Fatalf("header=%#v ok=%v", header, ok)
	}
	box, ok := CheckpointBoxFromJSON(data)
	if !ok {
		t.Fatal("checkpoint box rejected")
	}
	plain, ok := key.Open(CryptoCheckpoint, box.Box, CheckpointAAD(header))
	if !ok || !strings.Contains(string(plain), `"writers"`) || !strings.Contains(string(plain), "你好") {
		t.Fatalf("checkpoint plaintext=%s ok=%v", plain, ok)
	}
}
