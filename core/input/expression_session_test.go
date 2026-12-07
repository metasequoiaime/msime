// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"errors"
	"testing"

	msimeengine "msime/engine-go"
)

type expressionSessionFake struct {
	*fakeSession
	view         msimeengine.InputView
	viewErr      error
	candidate    msimeengine.InputCandidate
	candidateErr error
}

func (s *expressionSessionFake) View() (msimeengine.InputView, error) {
	return s.view, s.viewErr
}

func (s *expressionSessionFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	return s.candidate, s.candidateErr
}

func (s *expressionSessionFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return json.RawMessage(`{"delegated":true}`), nil
}

func TestExpressionSessionGeneratesUnitCandidateFromCurrentView(t *testing.T) {
	base := &expressionSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeExpression,
			EditingText:    "V3jin'g",
			CandidateCount: 3,
		},
	}
	session := NewExpressionSession(base)
	candidate, err := session.Candidate(7, 2)
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Generation != 7 || candidate.Row != 2 || candidate.Seat != 2 || candidate.Source != msimeengine.SourceGenerated || candidate.Text != "3斤=1500克" {
		t.Fatalf("candidate = %#v", candidate)
	}
}

func TestExpressionSessionGeneratesArithmeticCandidate(t *testing.T) {
	base := &expressionSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     8,
			LocalMode:      msimeengine.LocalModeExpression,
			EditingText:    "V1+2",
			CandidateCount: 3,
		},
	}
	session := NewExpressionSession(base)
	candidate, err := session.Candidate(8, 1)
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Text != "1+2=3" || candidate.Code != "" || candidate.Source != msimeengine.SourceGenerated {
		t.Fatalf("candidate = %#v", candidate)
	}
}

func TestExpressionSessionDelegatesStaleInvalidAndUnmatchedRequests(t *testing.T) {
	base := &expressionSessionFake{
		fakeSession:  &fakeSession{},
		candidate:    msimeengine.InputCandidate{Text: "delegated"},
		candidateErr: errors.New("delegated error"),
		view:         msimeengine.InputView{Generation: 7, LocalMode: msimeengine.LocalModeExpression, EditingText: "V1+2", CandidateCount: 3},
	}
	session := NewExpressionSession(base)
	for _, test := range []struct {
		name       string
		generation uint64
		row        uint32
		wantText   string
	}{
		{name: "stale", generation: 6, row: 0, wantText: "delegated"},
		{name: "row", generation: 7, row: 3, wantText: "delegated"},
	} {
		candidate, err := session.Candidate(test.generation, test.row)
		if !errors.Is(err, base.candidateErr) || candidate.Text != test.wantText {
			t.Fatalf("%s candidate = %#v, %v", test.name, candidate, err)
		}
	}
	base.view.EditingText = "V1xyz"
	base.candidateErr = nil
	candidate, err := session.Candidate(7, 0)
	if err != nil || candidate.Text != "delegated" {
		t.Fatalf("unmatched candidate = %#v, %v", candidate, err)
	}
}

func TestExpressionSessionProjectsCandidatesJSON(t *testing.T) {
	base := &expressionSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeExpression,
			EditingText:    "V1+2",
			CandidateCount: 3,
		},
	}
	session := NewExpressionSession(base)
	rows, err := session.CandidatesJSON(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot sessionCandidateSnapshot
	if err := json.Unmarshal(rows, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Generation != 7 || len(snapshot.Candidates) != 3 || snapshot.Candidates[1].Text != "1+2=3" ||
		snapshot.Candidates[1].Source != uint8(msimeengine.SourceGenerated) {
		t.Fatalf("candidates = %s", rows)
	}
	rows, err = session.CandidatesJSON(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rows, &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Candidates) != 1 || snapshot.Candidates[0].ID.Index != 1 || snapshot.Candidates[0].Text != "1+2=3" {
		t.Fatalf("range = %s", rows)
	}
}

func TestExpressionSessionKeepsCandidatesJSONDelegatedWhenRowsDiffer(t *testing.T) {
	base := &expressionSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeExpression,
			EditingText:    "V1+2",
			CandidateCount: 4,
		},
	}
	rows, err := NewExpressionSession(base).CandidatesJSON(0, 0)
	if err != nil || string(rows) != `{"delegated":true}` {
		t.Fatalf("candidates = %s, %v", rows, err)
	}
}
