package sync

import (
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

type keyringRemoteFake struct {
	lists map[string][]string
	files map[string][]byte
}

func (fake keyringRemoteFake) List(path string) ([]string, error)       { return fake.lists[path], nil }
func (fake keyringRemoteFake) Get(path string, _ int64) ([]byte, error) { return fake.files[path], nil }

func TestRefreshCachedKeyringReplaysRemoteDeviceEvent(t *testing.T) {
	secret := strings.Repeat("\x05", 32)
	private, err := ecdh.X25519().NewPrivateKey([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	public := private.PublicKey().Bytes()
	digest := sha256.Sum256(public)
	deviceID := hex.EncodeToString(digest[:16])
	publicKey := base64.RawURLEncoding.EncodeToString(public)
	zeroHead := strings.Repeat("0", 64)
	snapshot := []byte(`{"format":"msime-clipboard","version":1,"epoch":0,"seq":0,"head":"` + zeroHead + `","state":{"enabled":true,"retention_days":0,"key_id":null,"generation":0,"devices":[],"wraps":{},"items":[]}}`)
	event := []byte(`{"seq":1,"prev":"` + zeroHead + `","nonce":"` + strings.Repeat("a", 32) + `","at":1760000000,"op":"register","device_id":"` + deviceID + `","public_key":"` + publicKey + `","name":"合成设备"}`)
	fake := keyringRemoteFake{
		lists: map[string][]string{
			keyringFlatRoot:                   {"epoch-000000"},
			keyringFlatRoot + "epoch-000000/": {"snapshot.json", "e-000000000001.json"},
		},
		files: map[string][]byte{
			keyringFlatRoot + "epoch-000000/snapshot.json":       snapshot,
			keyringFlatRoot + "epoch-000000/e-000000000001.json": event,
		},
	}
	data, err := RefreshCachedKeyring(fake, "https://dav.example.test/dav", "space")
	if err != nil {
		t.Fatal(err)
	}
	cache, ok := ParseCachedKeyring(data, "https://dav.example.test/dav", "space")
	if !ok || len(cache.Devices) != 1 || cache.Devices[0].DeviceID != deviceID || cache.Devices[0].Name != "合成设备" {
		t.Fatalf("cache=%#v ok=%v", cache, ok)
	}
}

func TestRefreshCachedKeyringRejectsBrokenEventChain(t *testing.T) {
	zeroHead := strings.Repeat("0", 64)
	snapshot := []byte(`{"format":"msime-clipboard","version":1,"epoch":0,"seq":0,"head":"` + zeroHead + `","state":{"enabled":true,"retention_days":0,"key_id":null,"generation":0,"devices":[],"wraps":{},"items":[]}}`)
	event := []byte(`{"seq":1,"prev":"` + strings.Repeat("b", 64) + `","nonce":"` + strings.Repeat("a", 32) + `","at":1760000000,"op":"clear"}`)
	fake := keyringRemoteFake{
		lists: map[string][]string{keyringFlatRoot: {"epoch-000000"}, keyringFlatRoot + "epoch-000000/": {"snapshot.json", "e-000000000001.json"}},
		files: map[string][]byte{keyringFlatRoot + "epoch-000000/snapshot.json": snapshot, keyringFlatRoot + "epoch-000000/e-000000000001.json": event},
	}
	if _, err := RefreshCachedKeyring(fake, "https://dav.example.test/dav", "space"); err == nil {
		t.Fatal("broken event chain accepted")
	}
	var value map[string]any
	if json.Unmarshal(snapshot, &value) != nil {
		t.Fatal("test snapshot malformed")
	}
}
