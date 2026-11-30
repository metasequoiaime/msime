// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"errors"
	"testing"
)

func TestScriptPlanRejectsOlderABIWithoutTouchingTheOwner(t *testing.T) {
	session := &InputSession{lib: &Library{abi: 1<<16 | 16}}
	if err := session.SetScriptPlan([]byte(`{"packs":[]}`), nil); !errors.Is(err, StatusUnsupported) {
		t.Fatalf("old plan contract: %v", err)
	}
}
