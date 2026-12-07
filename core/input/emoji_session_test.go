// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"testing"

	msimeengine "msime/engine-go"
)

type emojiSessionFake struct {
	*fakeSession
	view          msimeengine.InputView
	candidates    json.RawMessage
	delegatedRow  uint32
	delegatedJSON bool
}

func (s *emojiSessionFake) View() (msimeengine.InputView, error) { return s.view, nil }
func (s *emojiSessionFake) Candidate(_ uint64, row uint32) (msimeengine.InputCandidate, error) {
	s.delegatedRow = row
	return msimeengine.InputCandidate{Text: "delegated"}, nil
}
func (s *emojiSessionFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	s.delegatedJSON = true
	return s.candidates, nil
}

func TestEmojiSessionProjectsCandidateSnapshot(t *testing.T) {
	base := &emojiSessionFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 7, LocalMode: msimeengine.LocalModeEmoji, CandidateCount: 1},
		candidates:  json.RawMessage(`{"generation":7,"candidates":[{"id":{"index":3},"text":"😀","code":"xiao","annotation":"注释","source":6,"fixed_position":2,"highlighted":true}]}`),
	}
	candidate, err := NewEmojiSession(base).Candidate(7, 0)
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Text != "😀" || candidate.Code != "xiao" || candidate.Annotation != "注释" || candidate.Seat != 3 || candidate.FixedPosition != 2 || candidate.Source != msimeengine.SourceEmoji {
		t.Fatalf("candidate = %#v", candidate)
	}
	if candidate.Flags&msimeengine.InputCandidateHighlighted == 0 {
		t.Fatalf("candidate flags = %d", candidate.Flags)
	}
}

func TestEmojiSessionDelegatesMalformedSnapshot(t *testing.T) {
	base := &emojiSessionFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 7, LocalMode: msimeengine.LocalModeKaomoji, CandidateCount: 1},
		candidates:  json.RawMessage(`{"generation":6,"candidates":[]}`),
	}
	candidate, err := NewEmojiSession(base).Candidate(7, 0)
	if err != nil || candidate.Text != "delegated" || base.delegatedRow != 0 {
		t.Fatalf("candidate = %#v, err = %v, delegated row = %d", candidate, err, base.delegatedRow)
	}
}

func TestEmojiSessionProjectsCandidateSnapshotRange(t *testing.T) {
	base := &emojiSessionFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 7, LocalMode: msimeengine.LocalModeKaomoji, CandidateCount: 2, Highlighted: 1},
		candidates:  json.RawMessage(`{"generation":7,"candidates":[{"id":{"index":3},"text":"😀","source":6},{"id":{"index":5},"text":"🙂","source":6}]}`),
	}
	rows, err := NewEmojiSession(base).CandidatesJSON(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot sessionCandidateSnapshot
	if err := json.Unmarshal(rows, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Generation != 7 || len(snapshot.Candidates) != 1 || snapshot.Candidates[0].ID.Index != 5 || !snapshot.Candidates[0].Highlighted {
		t.Fatalf("snapshot = %#v", snapshot)
	}
}

func TestEmojiSessionDelegatesMismatchedCandidateCount(t *testing.T) {
	base := &emojiSessionFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 7, LocalMode: msimeengine.LocalModeEmoji, CandidateCount: 2},
		candidates:  json.RawMessage(`{"generation":7,"candidates":[{"id":{"index":3},"text":"😀","source":6}]}`),
	}
	_, err := NewEmojiSession(base).CandidatesJSON(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !base.delegatedJSON {
		t.Fatal("candidates snapshot was not delegated")
	}
}

func TestEmojiSessionDelegatesEnabledEntry(t *testing.T) {
	base := &emojiSessionFake{fakeSession: &fakeSession{}, view: msimeengine.InputView{Flags: msimeengine.ViewFocused, Scheme: msimeengine.SchemeQuanpin}}
	session := NewEmojiSessionWithHost(base, []byte(`{"preferences":{"local_modes":{"emoji":true,"kaomoji":true,"shift_letter_entry":true}}}`))
	for _, codepoint := range []rune{'E', 'M'} {
		if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: codepoint, Modifiers: msimeengine.InputKeyShift}); err != nil {
			t.Fatal(err)
		}
	}
	if len(base.keys) != 2 {
		t.Fatalf("entry calls = %d", len(base.keys))
	}
}

func TestEmojiSessionBlocksDisabledEntry(t *testing.T) {
	base := &emojiSessionFake{fakeSession: &fakeSession{}, view: msimeengine.InputView{Flags: msimeengine.ViewFocused, Scheme: msimeengine.SchemeQuanpin}}
	session := NewEmojiSessionWithHost(base, []byte(`{"preferences":{"local_modes":{"emoji":false,"kaomoji":true,"shift_letter_entry":true}}}`))
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'E', Modifiers: msimeengine.InputKeyShift})
	if err != nil || result.Flags != msimeengine.InputAllowsFallback || len(base.keys) != 0 {
		t.Fatalf("disabled entry = %#v, keys = %d, err = %v", result, len(base.keys), err)
	}
}

func TestEmojiSessionLeavesWubiEntryToEngine(t *testing.T) {
	base := &emojiSessionFake{fakeSession: &fakeSession{}, view: msimeengine.InputView{Flags: msimeengine.ViewFocused, Scheme: msimeengine.SchemeWubi}}
	session := NewEmojiSessionWithHost(base, []byte(`{"preferences":{"local_modes":{"emoji":true,"shift_letter_entry":true}}}`))
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'E', Modifiers: msimeengine.InputKeyShift}); err != nil {
		t.Fatal(err)
	}
	if len(base.keys) != 1 {
		t.Fatalf("wubi entry calls = %d", len(base.keys))
	}
}
