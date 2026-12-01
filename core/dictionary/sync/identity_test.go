package sync

import (
	"encoding/base64"
	"testing"
)

func TestKeystoreValidationAndIdentityDerivation(t *testing.T) {
	secret := make([]byte, 32)
	key := make([]byte, 32)
	for index := range secret {
		secret[index] = 5
		key[index] = 7
	}
	value := "v1." + base64.RawURLEncoding.EncodeToString(secret) + ".1801d896b20d50b2b69e810fcec97551." + base64.RawURLEncoding.EncodeToString(key)
	if !ValidKeystore(value) {
		t.Fatal("valid approved keystore rejected")
	}
	identity, ok := IdentityFromKeystore(value)
	if !ok || identity.DeviceID == "" || identity.Code == "" || !identity.Approved {
		t.Fatalf("identity = %#v, ok = %v", identity, ok)
	}
	identity, ok = IdentityFromKeystore("v1." + base64.RawURLEncoding.EncodeToString(secret))
	if !ok || identity.Approved {
		t.Fatalf("unapproved identity = %#v, ok = %v", identity, ok)
	}
}

func TestInvalidKeystoresAreRejected(t *testing.T) {
	for _, value := range []string{"", "v2.x", "v1.bad", "v1." + base64.RawURLEncoding.EncodeToString(make([]byte, 31))} {
		if ValidKeystore(value) {
			t.Fatalf("invalid keystore accepted: %q", value)
		}
		if _, ok := IdentityFromKeystore(value); ok {
			t.Fatalf("invalid identity accepted: %q", value)
		}
	}
}
