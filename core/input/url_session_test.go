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

func TestURLSessionGeneratesFallbackAndEmailCandidates(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{
		Flags:          msimeengine.ViewFocused,
		LocalMode:      msimeengine.LocalModeURL,
		Preedit:        "alice@g",
		EditingText:    "alice@g",
		Generation:     7,
		CandidateCount: 4,
	}}
	session := NewURLSession(fake)
	first, err := session.Candidate(7, 0)
	if err != nil || first.Text != "alice@g" || first.Source != msimeengine.SourceFallback {
		t.Fatalf("fallback = %#v, %v", first, err)
	}
	second, err := session.Candidate(7, 1)
	if err != nil || second.Text != "alice@gmail.com" || second.Source != msimeengine.SourceFallback {
		t.Fatalf("email completion = %#v, %v", second, err)
	}
}

func TestURLSessionDelegatesUnknownCompletionRows(t *testing.T) {
	fake := &urlCandidateFake{punctuationSessionFake: punctuationSessionFake{view: msimeengine.InputView{
		LocalMode:      msimeengine.LocalModeURL,
		Preedit:        "alice@example.com",
		EditingText:    "alice@example.com",
		Generation:     7,
		CandidateCount: 2,
	}}}
	session := NewURLSession(fake)
	candidate, err := session.Candidate(7, 1)
	if err != nil || candidate.Text != "delegated" {
		t.Fatal(err)
	}
	if fake.keyCalls != 0 {
		t.Fatal("candidate lookup called key path")
	}
}

type urlCandidateFake struct {
	punctuationSessionFake
}

func (f *urlCandidateFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	return msimeengine.InputCandidate{Text: "delegated"}, nil
}
