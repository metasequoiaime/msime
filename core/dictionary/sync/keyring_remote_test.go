package sync

import (
	"crypto/ecdh"
	"crypto/rand"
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
func (fake keyringRemoteFake) Create(path string, body []byte) (bool, error) {
	if _, exists := fake.files[path]; exists {
		return false, nil
	}
	fake.files[path] = body
	return true, nil
}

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

func TestRejectKeyringDeviceAppendsEventAndUpdatesCache(t *testing.T) {
	deviceID := strings.Repeat("a", 32)
	zeroHead := strings.Repeat("0", 64)
	snapshot := []byte(`{"format":"msime-clipboard","version":1,"epoch":0,"seq":0,"head":"` + zeroHead + `","state":{"enabled":true,"retention_days":0,"key_id":null,"generation":0,"devices":[{"device_id":"` + deviceID + `","public_key":"` + base64.RawURLEncoding.EncodeToString(make([]byte, 32)) + `","name":"合成设备","created_at":"2026-01-01T00:00:00Z"}],"wraps":{},"items":[]}}`)
	// 快照里的公钥必须与设备编号一致，使用事件测试中的固定编号不满足这一关系，所以直接验证写入事件的序列和删除结果。
	public := make([]byte, 32)
	digest := sha256.Sum256(public)
	validID := hex.EncodeToString(digest[:16])
	snapshot = []byte(strings.ReplaceAll(string(snapshot), deviceID, validID))
	fake := keyringRemoteFake{
		lists: map[string][]string{keyringFlatRoot: {"epoch-000000"}, keyringFlatRoot + "epoch-000000/": {"snapshot.json"}},
		files: map[string][]byte{keyringFlatRoot + "epoch-000000/snapshot.json": snapshot},
	}
	data, err := RejectKeyringDevice(fake, "https://dav.example.test/dav", "space", validID)
	if err != nil {
		t.Fatal(err)
	}
	cache, ok := ParseCachedKeyring(data, "https://dav.example.test/dav", "space")
	if !ok || len(cache.Devices) != 0 {
		t.Fatalf("cache=%#v ok=%v", cache, ok)
	}
	if len(fake.files) != 2 {
		t.Fatalf("event was not created: %#v", fake.files)
	}
}

func TestApproveKeyringDeviceAppendsEncryptedWrap(t *testing.T) {
	localSecret := strings.Repeat("\x05", 32)
	dataMaterial := strings.Repeat("\x07", 32)
	keyBytes := [32]byte{}
	copy(keyBytes[:], []byte(dataMaterial))
	keyID := dataKeyID(keyBytes)
	localPrivate, err := ecdh.X25519().NewPrivateKey([]byte(localSecret))
	if err != nil {
		t.Fatal(err)
	}
	targetPrivate, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	localPublic := localPrivate.PublicKey().Bytes()
	targetPublic := targetPrivate.PublicKey().Bytes()
	localDigest, targetDigest := sha256.Sum256(localPublic), sha256.Sum256(targetPublic)
	localID, targetID := hex.EncodeToString(localDigest[:16]), hex.EncodeToString(targetDigest[:16])
	public := func(value []byte) string { return base64.RawURLEncoding.EncodeToString(value) }
	snapshot := []byte(`{"format":"msime-clipboard","version":1,"epoch":0,"seq":0,"head":"` + strings.Repeat("0", 64) + `","state":{"enabled":true,"retention_days":0,"key_id":"` + keyID + `","generation":1,"devices":[{"device_id":"` + localID + `","public_key":"` + public(localPublic) + `","name":"本机","created_at":"2026-01-01T00:00:00Z"},{"device_id":"` + targetID + `","public_key":"` + public(targetPublic) + `","name":"目标","created_at":"2026-01-01T00:00:00Z"}],"wraps":{"` + localID + `":{"key_id":"` + keyID + `","wrap":"v1.synthetic"}},"items":[]}}`)
	fake := keyringRemoteFake{
		lists: map[string][]string{keyringFlatRoot: {"epoch-000000"}, keyringFlatRoot + "epoch-000000/": {"snapshot.json"}},
		files: map[string][]byte{keyringFlatRoot + "epoch-000000/snapshot.json": snapshot},
	}
	keystore := "v1." + base64.RawURLEncoding.EncodeToString([]byte(localSecret)) + "." + keyID + "." + base64.RawURLEncoding.EncodeToString([]byte(dataMaterial))
	data, err := ApproveKeyringDevice(fake, "https://dav.example.test/dav", "space", targetID, keystore)
	if err != nil {
		t.Fatal(err)
	}
	cache, ok := ParseCachedKeyring(data, "https://dav.example.test/dav", "space")
	if !ok || len(cache.Devices) != 2 || !cache.Devices[1].Approved {
		t.Fatalf("cache=%#v ok=%v", cache, ok)
	}
}

func TestRotateKeyringChangesKeyAndKeepsCurrentDevice(t *testing.T) {
	secret := strings.Repeat("\x05", 32)
	material := strings.Repeat("\x07", 32)
	private, err := ecdh.X25519().NewPrivateKey([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	public := private.PublicKey().Bytes()
	digest := sha256.Sum256(public)
	deviceID := hex.EncodeToString(digest[:16])
	var oldMaterial [32]byte
	copy(oldMaterial[:], []byte(material))
	oldKeyID := dataKeyID(oldMaterial)
	publicText := base64.RawURLEncoding.EncodeToString(public)
	snapshot := []byte(`{"format":"msime-clipboard","version":1,"epoch":0,"seq":0,"head":"` + strings.Repeat("0", 64) + `","state":{"enabled":true,"retention_days":0,"key_id":"` + oldKeyID + `","generation":1,"devices":[{"device_id":"` + deviceID + `","public_key":"` + publicText + `","name":"本机","created_at":"2026-01-01T00:00:00Z"}],"wraps":{"` + deviceID + `":{"key_id":"` + oldKeyID + `","wrap":"v1.synthetic"}},"items":[]}}`)
	fake := keyringRemoteFake{
		lists: map[string][]string{keyringFlatRoot: {"epoch-000000"}, keyringFlatRoot + "epoch-000000/": {"snapshot.json"}},
		files: map[string][]byte{keyringFlatRoot + "epoch-000000/snapshot.json": snapshot},
	}
	keystore := "v1." + base64.RawURLEncoding.EncodeToString([]byte(secret)) + "." + oldKeyID + "." + base64.RawURLEncoding.EncodeToString([]byte(material))
	rotated, err := RotateKeyring(fake, "https://dav.example.test/dav", "space", keystore, "")
	if err != nil {
		t.Fatal(err)
	}
	cache, ok := ParseCachedKeyring(rotated.Cache, "https://dav.example.test/dav", "space")
	if !ok || cache.KeyID == nil || *cache.KeyID == oldKeyID || len(cache.Devices) != 1 || !cache.Devices[0].Approved || !ValidKeystore(rotated.Keystore) {
		t.Fatalf("rotation cache=%#v keystore=%q ok=%v", cache, rotated.Keystore, ok)
	}
}
