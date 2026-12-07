// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"testing"

	msimeengine "msime/engine-go"
)

type japaneseSessionFake struct {
	*fakeSession
	view          msimeengine.InputView
	candidates    json.RawMessage
	delegated     bool
	delegatedJSON bool
}

func (s *japaneseSessionFake) View() (msimeengine.InputView, error) { return s.view, nil }
func (s *japaneseSessionFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	s.delegated = true
	return msimeengine.InputCandidate{Text: "delegated"}, nil
}
func (s *japaneseSessionFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	s.delegatedJSON = true
	return s.candidates, nil
}

func TestJapaneseSessionProjectsCandidateSnapshot(t *testing.T) {
	base := &japaneseSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     9,
			LocalMode:      msimeengine.LocalModeTemporaryJapanese,
			CandidateCount: 1,
		},
		candidates: json.RawMessage(`{"generation":9,"candidates":[{"id":{"index":4},"text":"合成","code":"ごうせい","source":13}]}`),
	}
	candidate, err := NewJapaneseSession(base).Candidate(9, 0)
	if err != nil || candidate.Text != "合成" || candidate.Code != "ごうせい" || candidate.Seat != 4 || candidate.Source != msimeengine.SourceMixedJapanese {
		t.Fatalf("candidate = %#v, err = %v", candidate, err)
	}
	if base.delegated {
		t.Fatal("candidate was delegated")
	}
}

func TestJapaneseSessionDelegatesOtherModesAndBadSnapshots(t *testing.T) {
	for _, mode := range []msimeengine.LocalMode{msimeengine.LocalModeNone, msimeengine.LocalModeEmoji} {
		base := &japaneseSessionFake{
			fakeSession: &fakeSession{},
			view:        msimeengine.InputView{Generation: 9, LocalMode: mode, CandidateCount: 1},
			candidates:  json.RawMessage(`{"generation":8,"candidates":[]}`),
		}
		candidate, err := NewJapaneseSession(base).Candidate(9, 0)
		if err != nil || candidate.Text != "delegated" || !base.delegated {
			t.Fatalf("mode %d candidate = %#v, err = %v, delegated = %v", mode, candidate, err, base.delegated)
		}
	}
}

func TestJapaneseSessionProjectsCandidateSnapshotRange(t *testing.T) {
	base := &japaneseSessionFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 9, LocalMode: msimeengine.LocalModeTemporaryJapanese, CandidateCount: 2, Highlighted: 1},
		candidates:  json.RawMessage(`{"generation":9,"candidates":[{"id":{"index":2},"text":"かな","source":7},{"id":{"index":6},"text":"仮名","source":7}]}`),
	}
	rows, err := NewJapaneseSession(base).CandidatesJSON(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot sessionCandidateSnapshot
	if err := json.Unmarshal(rows, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Generation != 9 || len(snapshot.Candidates) != 1 || snapshot.Candidates[0].ID.Index != 6 || !snapshot.Candidates[0].Highlighted {
		t.Fatalf("snapshot = %#v", snapshot)
	}
}

func TestJapaneseSessionDelegatesMismatchedCandidateCount(t *testing.T) {
	base := &japaneseSessionFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 9, LocalMode: msimeengine.LocalModeTemporaryJapanese, CandidateCount: 2},
		candidates:  json.RawMessage(`{"generation":9,"candidates":[{"id":{"index":2},"text":"かな","source":7}]}`),
	}
	_, err := NewJapaneseSession(base).CandidatesJSON(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !base.delegatedJSON {
		t.Fatal("candidates snapshot was not delegated")
	}
}

func TestJapaneseSessionDelegatesEnabledTemporaryEntry(t *testing.T) {
	base := &japaneseSessionFake{fakeSession: &fakeSession{}, view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewJapaneseSessionWithHost(base, []byte(`{"preferences":{"local_modes":{"temporary_japanese":true,"shift_letter_entry":true}}}`))
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'R', Modifiers: msimeengine.InputKeyShift}); err != nil {
		t.Fatal(err)
	}
	if len(base.keys) != 1 {
		t.Fatalf("temporary entry calls = %d", len(base.keys))
	}
}

func TestJapaneseSessionBlocksDisabledTemporaryEntry(t *testing.T) {
	base := &japaneseSessionFake{fakeSession: &fakeSession{}, view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewJapaneseSessionWithHost(base, []byte(`{"preferences":{"local_modes":{"temporary_japanese":false,"shift_letter_entry":true}}}`))
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'R', Modifiers: msimeengine.InputKeyShift})
	if err != nil || result.Flags != msimeengine.InputAllowsFallback || len(base.keys) != 0 {
		t.Fatalf("disabled entry = %#v, keys = %d, err = %v", result, len(base.keys), err)
	}
}

func TestJapaneseSessionLeavesTemporaryEntryToWubi(t *testing.T) {
	base := &japaneseSessionFake{fakeSession: &fakeSession{}, view: msimeengine.InputView{Flags: msimeengine.ViewFocused, Scheme: msimeengine.SchemeWubi}}
	session := NewJapaneseSessionWithHost(base, []byte(`{"preferences":{"local_modes":{"temporary_japanese":true,"shift_letter_entry":true}}}`))
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'R', Modifiers: msimeengine.InputKeyShift}); err != nil {
		t.Fatal(err)
	}
	if len(base.keys) != 1 {
		t.Fatalf("wubi entry calls = %d", len(base.keys))
	}
}
