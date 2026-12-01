package sync

import "testing"

func TestParseStoredKeystoreMatchesRelaySpaceAndKey(t *testing.T) {
	key := "v1.dGVzdA"
	if _, err := ParseStoredKeystore([]byte(`{"relay":"https://dav.example.test","space":"space","keystore":"`+key+`"}`), "https://dav.example.test/", "space"); err == nil {
		t.Fatal("invalid synthetic key was accepted")
	}
}
