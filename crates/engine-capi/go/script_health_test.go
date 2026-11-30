// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestScriptHealthOlderABIStopsBeforeTheOwner(t *testing.T) {
	session := &InputSession{lib: &Library{abi: 1<<16 | 17}}
	if err := session.AdoptScriptHealth(true); !errors.Is(err, StatusUnsupported) {
		t.Fatal(err)
	}
	if err := session.CloseWithScriptHealth(func(json.RawMessage) error { return nil }); !errors.Is(err, StatusUnsupported) {
		t.Fatal(err)
	}
	if err := session.PublishScriptHealth(func(json.RawMessage) error { t.Fatal("old ABI called writer"); return nil }); !errors.Is(err, StatusUnsupported) {
		t.Fatal(err)
	}
}
