package sync

import "testing"

func TestParseCachedKeyringReturnsValidatedDeviceIDs(t *testing.T) {
	data := []byte(`{"relay":"relay","space":"space","ledger":{"state":{"key_id":"0123456789abcdef0123456789abcdef","devices":[{"device_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}]}}}`)
	cache, ok := ParseCachedKeyring(data, "relay", "space")
	if !ok || cache.KeyID == nil || len(cache.Devices) != 1 || cache.Devices[0].DeviceID != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("cache=%#v ok=%v", cache, ok)
	}
}
