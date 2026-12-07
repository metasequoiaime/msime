// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"testing"

	msimeengine "msime/engine-go"
)

func TestEnglishSessionSwallowsDedicatedEnglishDigits(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewEnglishSession(fake)
	if _, err := session.SetMode(msimeengine.InputModeEnglish, 1); err != nil {
		t.Fatal(err)
	}
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: '7'})
	if err != nil {
		t.Fatal(err)
	}
	if result.Flags != msimeengine.InputHandled || result.Preedit != "" || fake.keyCalls != 0 {
		t.Fatalf("digit = %#v, key calls = %d", result, fake.keyCalls)
	}
}

func TestEnglishSessionLeavesLettersAndPunctuationToExistingOwners(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewEnglishSession(NewPunctuationSession(fake, []byte(`{"preferences":{"chinese_punctuation":true}}`)))
	if _, err := session.SetMode(msimeengine.InputModeEnglish, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'a'}); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: ','}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 1 {
		t.Fatalf("delegated calls = %d, want 1", fake.keyCalls)
	}
}

func TestEnglishSessionClearsModeOnFocusOut(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewEnglishSession(fake)
	if _, err := session.SetMode(msimeengine.InputModeEnglish, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Focus(msimeengine.Field{Op: msimeengine.FocusOut}); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: '7'}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 1 {
		t.Fatalf("post-focus-out key calls = %d, want 1", fake.keyCalls)
	}
}

func TestEnglishSessionGeneratesTemporaryEnglishRawCandidate(t *testing.T) {
	fake := &englishCandidateFake{punctuationSessionFake: punctuationSessionFake{view: msimeengine.InputView{
		LocalMode:      msimeengine.LocalModeTemporaryEnglish,
		EditingText:    "Yhello",
		Generation:     7,
		CandidateCount: 3,
	}}}
	candidate, err := NewEnglishSession(fake).Candidate(7, 0)
	if err != nil || candidate.Text != "hello" || candidate.Source != msimeengine.SourceGenerated {
		t.Fatalf("candidate = %#v, %v", candidate, err)
	}
}

func TestEnglishSessionDelegatesTemporaryEnglishNonFirstRows(t *testing.T) {
	fake := &englishCandidateFake{punctuationSessionFake: punctuationSessionFake{view: msimeengine.InputView{
		LocalMode:      msimeengine.LocalModeTemporaryEnglish,
		EditingText:    "Yhello",
		Generation:     7,
		CandidateCount: 3,
	}}}
	candidate, err := NewEnglishSession(fake).Candidate(7, 1)
	if err != nil || candidate.Text != "delegated" {
		t.Fatalf("candidate = %#v, %v", candidate, err)
	}
}

type englishCandidateFake struct {
	punctuationSessionFake
}

func (f *englishCandidateFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	return msimeengine.InputCandidate{Text: "delegated"}, nil
}
