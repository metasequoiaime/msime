// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"strings"
	"testing"

	msimeengine "msime/engine-go"
)

func TestURLSessionSwallowsAcceptedKeysAtLimit(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{
		Flags:        msimeengine.ViewFocused,
		LocalMode:    msimeengine.LocalModeURL,
		Preedit:      strings.Repeat("a", 512),
		PreeditCaret: 512,
		Generation:   7,
	}}
	session := NewURLSession(fake)
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'b'})
	if err != nil {
		t.Fatal(err)
	}
	if result.Flags != msimeengine.InputHandled || fake.keyCalls != 0 {
		t.Fatalf("accepted key = %#v, key calls = %d", result, fake.keyCalls)
	}
}

func TestURLSessionDelegatesRejectedKeysAtLimit(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{
		Flags:        msimeengine.ViewFocused,
		LocalMode:    msimeengine.LocalModeURL,
		Preedit:      strings.Repeat("a", 512),
		PreeditCaret: 512,
	}}
	session := NewURLSession(fake)
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: ' '}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 1 {
		t.Fatalf("rejected key calls = %d, want 1", fake.keyCalls)
	}
}

func TestURLSessionDoesNotSwallowBeforeLimit(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{
		Flags:     msimeengine.ViewFocused,
		LocalMode: msimeengine.LocalModeURL,
		Preedit:   "www.example",
	}}
	session := NewURLSession(fake)
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'x'}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 1 {
		t.Fatalf("short URL key calls = %d, want 1", fake.keyCalls)
	}
}
