// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"errors"
	"strings"
	"testing"
)

func TestWubiCodesRejectsInvalidTextBeforeEngine(t *testing.T) {
	for _, text := range []string{"hello\nworld", "bad\x00text", strings.Repeat("a", 4097)} {
		if err := wubiCodesTextBoundary(text); !errors.Is(err, StatusInvalidArgument) {
			t.Fatalf("text %q error = %v", text, err)
		}
	}
	if err := wubiCodesTextBoundary("合成"); err != nil {
		t.Fatal(err)
	}
}
