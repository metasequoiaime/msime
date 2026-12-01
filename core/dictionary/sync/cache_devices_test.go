package sync

import "testing"

func TestParseCachedKeyringReturnsValidatedDeviceIDs(t *testing.T) {
	data := []byte(`{"relay":"relay","space":"space","ledger":{"state":{"key_id":"0123456789abcdef0123456789abcdef","devices":[{"device_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","name":"合成设备","created_at":"2026-01-01T00:00:00Z"}],"wraps":{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":{"key_id":"0123456789abcdef0123456789abcdef"}}}}}`)
	cache, ok := ParseCachedKeyring(data, "relay", "space")
	if !ok || cache.KeyID == nil || len(cache.Devices) != 1 || cache.Devices[0].DeviceID != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || !cache.Devices[0].Approved || cache.Devices[0].Name != "合成设备" {
		t.Fatalf("cache=%#v ok=%v", cache, ok)
	}
}
