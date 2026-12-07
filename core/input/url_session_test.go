// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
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

func TestURLSessionProjectsCandidatesJSON(t *testing.T) {
	fake := &urlSnapshotFake{punctuationSessionFake: punctuationSessionFake{view: msimeengine.InputView{
		LocalMode:      msimeengine.LocalModeURL,
		Preedit:        "alice@g",
		Generation:     7,
		CandidateCount: 3,
	}}}
	rows, err := NewURLSession(fake).CandidatesJSON(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot sessionCandidateSnapshot
	if err := json.Unmarshal(rows, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Generation != 7 || len(snapshot.Candidates) != 3 || snapshot.Candidates[0].Text != "alice@g" ||
		snapshot.Candidates[1].Text != "alice@gmail.com" || snapshot.Candidates[1].Source != uint8(msimeengine.SourceFallback) {
		t.Fatalf("candidates = %s", rows)
	}
	rows, err = NewURLSession(fake).CandidatesJSON(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rows, &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Candidates) != 1 || snapshot.Candidates[0].ID.Index != 1 {
		t.Fatalf("range = %s", rows)
	}
}

func TestURLSessionKeepsCandidatesJSONDelegatedWhenRowsDiffer(t *testing.T) {
	fake := &urlSnapshotFake{punctuationSessionFake: punctuationSessionFake{view: msimeengine.InputView{
		LocalMode:      msimeengine.LocalModeURL,
		Preedit:        "alice@g",
		Generation:     7,
		CandidateCount: 5,
	}}}
	rows, err := NewURLSession(fake).CandidatesJSON(0, 0)
	if err != nil || string(rows) != `{"delegated":true}` {
		t.Fatalf("delegated = %s, %v", rows, err)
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

type urlSnapshotFake struct {
	punctuationSessionFake
}

func (f *urlSnapshotFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return json.RawMessage(`{"delegated":true}`), nil
}

func (f *urlCandidateFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	return msimeengine.InputCandidate{Text: "delegated"}, nil
}
