// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"testing"

	msimeengine "msime/engine-go"
)

type emojiSessionFake struct {
	*fakeSession
	view         msimeengine.InputView
	candidates   json.RawMessage
	delegatedRow uint32
}

func (s *emojiSessionFake) View() (msimeengine.InputView, error) { return s.view, nil }
func (s *emojiSessionFake) Candidate(_ uint64, row uint32) (msimeengine.InputCandidate, error) {
	s.delegatedRow = row
	return msimeengine.InputCandidate{Text: "delegated"}, nil
}
func (s *emojiSessionFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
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
