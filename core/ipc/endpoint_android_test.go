//go:build linux && android

package ipc

import (
	"strings"
	"testing"
)

func TestAndroidSocketAddressUsesAbstractNamespaceAndBounds(t *testing.T) {
	address, err := androidSocketAddress("msime-core-🌲")
	if err != nil || address.Net != "unix" || address.Name != "@msime-core-🌲" {
		t.Fatalf("unexpected Android socket address: %#v %v", address, err)
	}
	for _, name := range []string{"", "nested/name", "bad\x00name", strings.Repeat("a", androidSocketNameLimit+1)} {
		if _, err := androidSocketAddress(name); err != ErrProtocol {
			t.Fatalf("accepted invalid Android socket name %q: %v", name, err)
		}
	}
}
