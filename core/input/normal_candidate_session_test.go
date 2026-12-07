// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"testing"

	msimeengine "msime/engine-go"
)

type normalCandidateFake struct {
	*fakeSession
	view          msimeengine.InputView
	candidates    json.RawMessage
	delegated     bool
	delegatedJSON bool
}

func (s *normalCandidateFake) View() (msimeengine.InputView, error) { return s.view, nil }
func (s *normalCandidateFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	s.delegated = true
	return msimeengine.InputCandidate{Text: "delegated"}, nil
}
func (s *normalCandidateFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	s.delegatedJSON = true
	return s.candidates, nil
}

func TestNormalCandidateSessionProjectsCandidateSnapshot(t *testing.T) {
	base := &normalCandidateFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 13, LocalMode: msimeengine.LocalModeNone, CandidateCount: 1},
		candidates:  json.RawMessage(`{"generation":13,"candidates":[{"id":{"index":7},"text":"合成候选","code":"hecheng","source":2,"highlighted":true}]}`),
	}
	candidate, err := NewNormalCandidateSession(base).Candidate(13, 0)
	if err != nil || candidate.Text != "合成候选" || candidate.Code != "hecheng" || candidate.Seat != 7 || candidate.Source != msimeengine.SourceCloudSuggestion {
		t.Fatalf("candidate = %#v, err = %v", candidate, err)
	}
	if candidate.Flags&msimeengine.InputCandidateHighlighted == 0 || base.delegated {
		t.Fatalf("candidate flags = %d, delegated = %v", candidate.Flags, base.delegated)
	}
}

func TestNormalCandidateSessionDelegatesLocalModes(t *testing.T) {
	base := &normalCandidateFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 13, LocalMode: msimeengine.LocalModeExpression, CandidateCount: 1},
		candidates:  json.RawMessage(`{"generation":13,"candidates":[]}`),
	}
	candidate, err := NewNormalCandidateSession(base).Candidate(13, 0)
	if err != nil || candidate.Text != "delegated" || !base.delegated {
		t.Fatalf("candidate = %#v, err = %v, delegated = %v", candidate, err, base.delegated)
	}
}

func TestNormalCandidateSessionProjectsCandidateSnapshotRange(t *testing.T) {
	base := &normalCandidateFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 13, LocalMode: msimeengine.LocalModeNone, CandidateCount: 2, Highlighted: 1},
		candidates:  json.RawMessage(`{"generation":13,"candidates":[{"id":{"index":4},"text":"你好","source":0},{"id":{"index":8},"text":"你号","source":2}]}`),
	}
	rows, err := NewNormalCandidateSession(base).CandidatesJSON(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot sessionCandidateSnapshot
	if err := json.Unmarshal(rows, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Generation != 13 || len(snapshot.Candidates) != 1 || snapshot.Candidates[0].ID.Index != 8 || !snapshot.Candidates[0].Highlighted {
		t.Fatalf("snapshot = %#v", snapshot)
	}
}

func TestNormalCandidateSessionDelegatesMismatchedCandidateCount(t *testing.T) {
	base := &normalCandidateFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 13, LocalMode: msimeengine.LocalModeNone, CandidateCount: 2},
		candidates:  json.RawMessage(`{"generation":13,"candidates":[{"id":{"index":4},"text":"你好","source":0}]}`),
	}
	_, err := NewNormalCandidateSession(base).CandidatesJSON(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !base.delegatedJSON {
		t.Fatal("candidates snapshot was not delegated")
	}
}
