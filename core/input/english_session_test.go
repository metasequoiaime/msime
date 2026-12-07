// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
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

func TestEnglishSessionDelegatesEnabledTemporaryEnglishEntry(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewEnglishSessionWithHost(fake, []byte(`{"preferences":{"local_modes":{"temporary_english":true,"shift_letter_entry":true}}}`))
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'Y', Modifiers: msimeengine.InputKeyShift}); err != nil {
		t.Fatal(err)
	}
	if fake.keyCalls != 1 {
		t.Fatalf("temporary entry calls = %d", fake.keyCalls)
	}
}

func TestEnglishSessionBlocksDisabledTemporaryEnglishEntry(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewEnglishSessionWithHost(fake, []byte(`{"preferences":{"local_modes":{"temporary_english":false,"shift_letter_entry":true}}}`))
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'Y', Modifiers: msimeengine.InputKeyShift})
	if err != nil || result.Flags != msimeengine.InputAllowsFallback || fake.keyCalls != 0 {
		t.Fatalf("disabled temporary entry = %#v, key calls = %d, err = %v", result, fake.keyCalls, err)
	}
}

func TestEnglishSessionPassesSecondUppercaseToHost(t *testing.T) {
	fake := &punctuationSessionFake{view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewEnglishSessionWithHost(fake, []byte(`{"preferences":{"local_modes":{"temporary_english":true,"shift_letter_entry":true}}}`))
	first, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'Z', Modifiers: msimeengine.InputKeyShift})
	if err != nil || first.Flags != msimeengine.InputAllowsFallback || fake.keyCalls != 0 {
		t.Fatalf("first uppercase = %#v, key calls = %d", first, fake.keyCalls)
	}
	second, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'Y', Modifiers: msimeengine.InputKeyShift})
	if err != nil || second.Flags != msimeengine.InputAllowsFallback || fake.keyCalls != 0 {
		t.Fatalf("second uppercase = %#v, key calls = %d", second, fake.keyCalls)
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

func TestEnglishSessionProjectsTemporaryEnglishCandidatesJSON(t *testing.T) {
	fake := &englishSnapshotFake{punctuationSessionFake: punctuationSessionFake{view: msimeengine.InputView{
		LocalMode:      msimeengine.LocalModeTemporaryEnglish,
		EditingText:    "Yhello",
		Generation:     7,
		CandidateCount: 1,
	}}}
	rows, err := NewEnglishSession(fake).CandidatesJSON(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot sessionCandidateSnapshot
	if err := json.Unmarshal(rows, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Generation != 7 || len(snapshot.Candidates) != 1 || snapshot.Candidates[0].Text != "hello" ||
		snapshot.Candidates[0].Source != uint8(msimeengine.SourceGenerated) {
		t.Fatalf("candidates = %s", rows)
	}
}

func TestEnglishSessionDelegatesCandidatesJSONWhenDictionaryRowsExist(t *testing.T) {
	fake := &englishSnapshotFake{punctuationSessionFake: punctuationSessionFake{view: msimeengine.InputView{
		LocalMode:      msimeengine.LocalModeTemporaryEnglish,
		EditingText:    "Yhello",
		Generation:     7,
		CandidateCount: 2,
	}}}
	rows, err := NewEnglishSession(fake).CandidatesJSON(0, 0)
	if err != nil || string(rows) != `{"delegated":true}` {
		t.Fatalf("delegated = %s, %v", rows, err)
	}
}

type englishCandidateFake struct {
	punctuationSessionFake
}

type englishSnapshotFake struct {
	punctuationSessionFake
}

func (f *englishSnapshotFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return json.RawMessage(`{"delegated":true}`), nil
}

func (f *englishCandidateFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	return msimeengine.InputCandidate{Text: "delegated"}, nil
}
