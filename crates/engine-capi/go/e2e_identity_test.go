package msimeengine

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestPureE2EIdentityDoesNotRequireNativeLibrary(t *testing.T) {
	secret := strings.Repeat("\x01", 32)
	encode := base64.RawURLEncoding.EncodeToString([]byte(secret))
	if valid, err := E2EHasIdentity("clipboard", "v1."+encode); err != nil || !valid {
		t.Fatalf("valid=%v err=%v", valid, err)
	}
	stored := "v1." + encode
	if conflict, err := E2EOtherIdentity("clipboard", &stored, stored); err != nil || conflict != nil {
		t.Fatalf("conflict=%v err=%v", conflict, err)
	}
}
