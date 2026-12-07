// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"testing"

	msimeengine "msime/engine-go"
)

type candidateViewFake struct {
	*fakeSession
	view         msimeengine.InputView
	viewJSON     json.RawMessage
	candidates   json.RawMessage
	viewJSONCall bool
}

func (s *candidateViewFake) View() (msimeengine.InputView, error) { return s.view, nil }
func (s *candidateViewFake) ViewJSON() (json.RawMessage, error) {
	s.viewJSONCall = true
	return s.viewJSON, nil
}
func (s *candidateViewFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return s.candidates, nil
}

func TestCandidateViewSessionProjectsCandidatesJSONIntoView(t *testing.T) {
	base := &candidateViewFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 21, CandidateCount: 1},
		viewJSON:    json.RawMessage(`{"generation":21,"candidates":[{"id":{"index":0},"text":"旧候选"}]}`),
		candidates:  json.RawMessage(`{"generation":21,"candidates":[{"id":{"index":4},"text":"Go候选","code":"gocandidate","source":2,"highlighted":true}]}`),
	}
	raw, err := NewCandidateViewSession(base).ViewJSON()
	if err != nil || !base.viewJSONCall {
		t.Fatalf("view = %s, err = %v, called = %v", raw, err, base.viewJSONCall)
	}
	var document struct {
		Candidates []sessionCandidateSnapshotRow `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Candidates) != 1 || document.Candidates[0].Text != "Go候选" || document.Candidates[0].ID.Index != 4 {
		t.Fatalf("candidates = %#v", document.Candidates)
	}
}

func TestCandidateViewSessionPreservesViewOnMismatchedSnapshot(t *testing.T) {
	base := &candidateViewFake{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 21, CandidateCount: 1},
		viewJSON:    json.RawMessage(`{"generation":21,"candidates":[{"id":{"index":0},"text":"原候选"}]}`),
		candidates:  json.RawMessage(`{"generation":20,"candidates":[]}`),
	}
	raw, err := NewCandidateViewSession(base).ViewJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != string(base.viewJSON) {
		t.Fatalf("view = %s, want %s", raw, base.viewJSON)
	}
}
