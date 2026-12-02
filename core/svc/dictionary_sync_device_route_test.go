package svc

import (
	"context"
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/netx"
	"msime/core/prefs"
)

func TestDictionarySyncDevicesUsesGoProjectionForCachedKeyring(t *testing.T) {
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	secret := strings.Repeat("\x05", 32)
	private, err := ecdh.X25519().NewPrivateKey([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	public := private.PublicKey().Bytes()
	digest := sha256.Sum256(public)
	deviceID := hex.EncodeToString(digest[:16])
	relay := preferences.DictionarySyncWebDav.URL
	space := ""
	spaceDigest := sha256.Sum256([]byte("webdav\x00" + relay + "\x00" + preferences.DictionarySyncWebDav.Username))
	space = hex.EncodeToString(spaceDigest[:16])
	keystore := "v1." + base64.RawURLEncoding.EncodeToString([]byte(secret))
	storedKeystore := map[string]any{"relay": relay, "space": space, "keystore": keystore}
	cache := map[string]any{
		"relay": relay,
		"space": space,
		"ledger": map[string]any{"state": map[string]any{
			"enabled": true,
			"key_id":  "0123456789abcdef0123456789abcdef",
			"devices": []any{
				map[string]any{"device_id": deviceID, "public_key": base64.RawURLEncoding.EncodeToString(public), "name": "合成本机", "created_at": "2026-01-01T00:00:00Z"},
				map[string]any{"device_id": strings.Repeat("b", 32), "public_key": "", "name": "合成设备", "created_at": "2026-01-02T00:00:00Z"},
			},
			"wraps": map[string]any{deviceID: map[string]any{"key_id": "0123456789abcdef0123456789abcdef", "wrap": "v1.synthetic"}},
		}},
	}
	for name, value := range map[string]any{"cloud-clipboard-relay-keystore": storedKeystore, "cloud-clipboard-webdav-state": cache} {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	params, err := json.Marshal(map[string]any{
		"host_options":      options,
		"account_directory": directory,
		"action":            map[string]any{"operation": "devices"},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := dictionarySyncBoundary(&Request{Method: "dictionary_sync", Params: params}, &Deps{})
	var envelope struct {
		Value struct {
			Status   string `json:"status"`
			DeviceID string `json:"device_id"`
			Devices  []struct {
				Name     string `json:"name"`
				Approved bool   `json:"approved"`
				Current  bool   `json:"current"`
				Code     string `json:"code"`
			} `json:"devices"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Value.Status != "ready" || envelope.Value.DeviceID != deviceID || len(envelope.Value.Devices) != 2 {
		t.Fatalf("devices = %s", raw)
	}
	if !envelope.Value.Devices[0].Approved || !envelope.Value.Devices[0].Current || envelope.Value.Devices[0].Code == "" || envelope.Value.Devices[1].Name != "合成设备" {
		t.Fatalf("device projection = %s", raw)
	}
}

func TestDictionarySyncDevicesWithUnavailableRemoteDoesNotUseRustFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	network := netx.NewService(netx.Options{SystemProxy: func() (string, string, string) { return "", "", "" }})
	defer network.Close()
	directory := t.TempDir()
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = server.URL
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options := dictionaryTestOptions(t)
	options["preferences"] = preferences
	spaceDigest := sha256.Sum256([]byte("webdav\x00" + server.URL + "\x00" + preferences.DictionarySyncWebDav.Username))
	space := hex.EncodeToString(spaceDigest[:16])
	secret := strings.Repeat("\x05", 32)
	private, err := ecdh.X25519().NewPrivateKey([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	publicDigest := sha256.Sum256(private.PublicKey().Bytes())
	keyring := map[string]any{
		"relay":    server.URL,
		"space":    space,
		"keystore": "v1." + base64.RawURLEncoding.EncodeToString([]byte(secret)) + ".1801d896b20d50b2b69e810fcec97551." + base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("\x07", 32))),
	}
	if err := os.WriteFile(filepath.Join(directory, "cloud-clipboard-relay-keystore"), dictionarySyncMustJSON(t, keyring), 0o600); err != nil {
		t.Fatal(err)
	}
	params, err := json.Marshal(map[string]any{
		"host_options":      options,
		"account_directory": directory,
		"action":            map[string]any{"operation": "devices"},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := &remainingRustFake{}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Network: network, Rust: fallback})
	if string(raw) != `{"error":"dictionary_sync_unsupported","ok":false}` || fallback.called("dictionary_sync") {
		t.Fatalf("devices = %s, fallback=%v, device=%x", raw, fallback.called("dictionary_sync"), publicDigest[:4])
	}
}

func TestDictionarySyncDeviceWriteWithUnavailableNetworkDoesNotUseRustFallback(t *testing.T) {
	directory := t.TempDir()
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options := dictionaryTestOptions(t)
	options["preferences"] = preferences
	keystore := map[string]any{
		"relay":    preferences.DictionarySyncWebDav.URL,
		"space":    dictionarysyncTestSpace(preferences.DictionarySyncWebDav.URL, preferences.DictionarySyncWebDav.Username),
		"keystore": "v1." + base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("\x05", 32))),
	}
	if err := os.WriteFile(filepath.Join(directory, "cloud-clipboard-relay-keystore"), dictionarySyncMustJSON(t, keystore), 0o600); err != nil {
		t.Fatal(err)
	}
	params, err := json.Marshal(map[string]any{
		"host_options":      options,
		"account_directory": directory,
		"action":            map[string]any{"operation": "reject", "device_id": strings.Repeat("a", 32)},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := &remainingRustFake{}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"dictionary_sync_unavailable","ok":false}` || fallback.called("dictionary_sync") {
		t.Fatalf("reject = %s, fallback=%v", raw, fallback.called("dictionary_sync"))
	}
}

func TestDictionarySyncRekeyActionsWithUnavailableDependenciesDoNotUseRustFallback(t *testing.T) {
	directory := t.TempDir()
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options := dictionaryTestOptions(t)
	options["preferences"] = preferences
	keystore := map[string]any{
		"relay":    preferences.DictionarySyncWebDav.URL,
		"space":    dictionarysyncTestSpace(preferences.DictionarySyncWebDav.URL, preferences.DictionarySyncWebDav.Username),
		"keystore": "v1." + base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("\x05", 32))),
	}
	if err := os.WriteFile(filepath.Join(directory, "cloud-clipboard-relay-keystore"), dictionarySyncMustJSON(t, keystore), 0o600); err != nil {
		t.Fatal(err)
	}
	fallback := &remainingRustFake{}
	for _, action := range []map[string]any{
		{"operation": "remove", "device_id": strings.Repeat("a", 32)},
		{"operation": "reset"},
		{"operation": "restart"},
	} {
		params, err := json.Marshal(map[string]any{
			"host_options":      options,
			"account_directory": directory,
			"action":            action,
		})
		if err != nil {
			t.Fatal(err)
		}
		raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fallback})
		if string(raw) != `{"error":"dictionary_sync_unavailable","ok":false}` {
			t.Fatalf("action=%v response=%s", action, raw)
		}
	}
	if fallback.called("dictionary_sync") {
		t.Fatal("rekey action reached Rust fallback")
	}
}

func dictionarysyncTestSpace(relay, username string) string {
	digest := sha256.Sum256([]byte("webdav\x00" + strings.TrimRight(relay, "/") + "\x00" + username))
	return hex.EncodeToString(digest[:16])
}

func dictionarySyncMustJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
