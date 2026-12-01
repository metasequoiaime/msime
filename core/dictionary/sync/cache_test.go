package sync

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCacheHasDeviceChecksSpaceAndDeviceRegistration(t *testing.T) {
	deviceID := strings.Repeat("a", 32)
	data, err := json.Marshal(map[string]any{
		"relay":  "https://dav.example.test/dav",
		"space":  "space",
		"ledger": map[string]any{"state": map[string]any{"key_id": "key", "devices": []any{map[string]any{"device_id": deviceID}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !CacheHasDevice(data, "https://dav.example.test/dav", "space", deviceID) {
		t.Fatal("registered device not found")
	}
	if CacheHasDevice(data, "https://other.example.test/dav", "space", deviceID) || CacheHasDevice(data, "https://dav.example.test/dav", "space", strings.Repeat("b", 32)) {
		t.Fatal("cache accepted mismatched identity")
	}
}

func TestCacheHasDeviceRejectsUnknownFieldsAndMalformedLedger(t *testing.T) {
	valid := []byte(`{"relay":"relay","space":"space","ledger":{"state":{"key_id":"key","devices":[]}}}`)
	if CacheHasDevice(valid, "relay", "space", "device") {
		t.Fatal("empty device list accepted")
	}
	unknown := []byte(`{"relay":"relay","space":"space","ledger":{"state":{"key_id":"key","devices":[],"extra":true}}}`)
	if CacheHasDevice(unknown, "relay", "space", "device") {
		t.Fatal("unknown cache field accepted")
	}
}
