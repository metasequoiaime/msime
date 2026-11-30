// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"errors"
	"testing"
)

func TestE2EUnavailableOnAnOlderABI(t *testing.T) {
	for _, minor := range []uint32{1, 2} {
		library := &Library{abi: 1<<16 | minor}
		if _, err := library.E2EDrive([]byte(`{}`)); !errors.Is(err, StatusUnsupported) {
			t.Fatal("older ABI did not reject E2E drive", err)
		}
		if _, err := library.E2EHasIdentity("clipboard", "synthetic"); !errors.Is(err, StatusUnsupported) {
			t.Fatal("older ABI did not reject identity inspection", err)
		}
		if _, err := library.E2EOtherIdentity("clipboard", nil, "synthetic"); !errors.Is(err, StatusUnsupported) {
			t.Fatal("older ABI did not reject identity comparison", err)
		}
	}
}
