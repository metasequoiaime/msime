// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"errors"
	"testing"
)

func TestE2EDriveUnavailableOnAnOlderABI(t *testing.T) {
	for _, minor := range []uint32{1, 2} {
		library := &Library{abi: 1<<16 | minor}
		if _, err := library.E2EDrive([]byte(`{}`)); !errors.Is(err, StatusUnsupported) {
			t.Fatal("older ABI did not reject E2E drive", err)
		}
		if valid, err := library.E2EHasIdentity("clipboard", "synthetic"); err != nil || valid {
			t.Fatalf("pure identity inspection = %v, %v", valid, err)
		}
		if conflict, err := library.E2EOtherIdentity("clipboard", nil, "synthetic"); err != nil || conflict != nil {
			t.Fatalf("pure identity comparison = %v, %v", conflict, err)
		}
	}
}
