//go:build darwin

package macos

import "testing"

func TestPasteboardTypesProtectPrivateAndTransientCopies(t *testing.T) {
	if !PasteboardTypesCapturable([]string{"public.utf8-plain-text"}) {
		t.Fatal("plain text rejected")
	}
	if PasteboardTypesCapturable([]string{"public.png"}) {
		t.Fatal("nontext accepted")
	}
	for _, marker := range pasteboardExcludedTypes {
		if PasteboardTypesCapturable([]string{"public.utf8-plain-text", marker}) {
			t.Fatal(marker)
		}
	}
}
