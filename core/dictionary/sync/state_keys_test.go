package sync

import (
	"encoding/hex"
	"testing"
)

func TestParseStoredDataKeyLoadsRustHexSubkeys(t *testing.T) {
	event := hex.EncodeToString(make([]byte, 32))
	checkpointBytes := make([]byte, 32)
	checkpointBytes[0] = 1
	checkpointBytes[1] = 2
	checkpointBytes[2] = 3
	checkpoint := hex.EncodeToString(checkpointBytes)
	key, ok := ParseStoredDataKey([]byte(`{"key_id":"0123456789abcdef0123456789abcdef","event":"` + event + `","checkpoint":"` + checkpoint + `"}`))
	if !ok || key.KeyID == "" {
		t.Fatalf("key=%#v ok=%v", key, ok)
	}
}
