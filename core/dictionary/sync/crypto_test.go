package sync

import (
	"encoding/base64"
	"testing"
)

func TestDataKeySealsAndOpensWithPurposeAndAAD(t *testing.T) {
	key, ok := NewDataKey("0123456789abcdef0123456789abcdef", [32]byte{7})
	if !ok {
		t.Fatal("key rejected")
	}
	boxed, err := key.Seal(CryptoEvent, []byte("payload"), []byte("header"), make([]byte, nonceBytes))
	if err != nil {
		t.Fatal(err)
	}
	if plaintext, opened := key.Open(CryptoEvent, boxed, []byte("header")); !opened || string(plaintext) != "payload" {
		t.Fatalf("opened=%q ok=%v", plaintext, opened)
	}
	if _, opened := key.Open(CryptoEvent, boxed, []byte("other")); opened {
		t.Fatal("changed AAD was accepted")
	}
	if _, opened := key.Open(CryptoCheckpoint, boxed, []byte("header")); opened {
		t.Fatal("changed purpose was accepted")
	}
}

func TestDataKeyFromKeystoreDerivesTheRecordedKeyID(t *testing.T) {
	material := [32]byte{5}
	keyID := dataKeyID(material)
	value := "v1." + base64.RawURLEncoding.EncodeToString(make([]byte, 32)) + "." + keyID + "." + base64.RawURLEncoding.EncodeToString(material[:])
	key, ok := DataKeyFromKeystore(value)
	if !ok || key.KeyID != keyID {
		t.Fatalf("key=%#v ok=%v", key, ok)
	}
}

func TestDataKeyRejectsMalformedEnvelope(t *testing.T) {
	key, _ := NewDataKey("0123456789abcdef0123456789abcdef", [32]byte{7})
	for _, value := range []string{"", "v1.", "v2.AAAA", "v1.AAAA"} {
		if _, ok := key.Open(CryptoEvent, value, nil); ok {
			t.Fatalf("accepted %q", value)
		}
	}
}

func TestDataKeyFromKeystoreRejectsPendingIdentity(t *testing.T) {
	if _, ok := DataKeyFromKeystore("v1." + base64.RawURLEncoding.EncodeToString(make([]byte, 32))); ok {
		t.Fatal("pending identity produced a data key")
	}
}
