// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	msimeengine "msime/engine-go"
)

type datetimeSessionFake struct {
	*fakeSession
	view         msimeengine.InputView
	candidate    msimeengine.InputCandidate
	candidateErr error
}

func (s *datetimeSessionFake) View() (msimeengine.InputView, error) { return s.view, nil }

func (s *datetimeSessionFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	return s.candidate, s.candidateErr
}

func (s *datetimeSessionFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return json.RawMessage(`{"delegated":true}`), nil
}

func TestDateTimeSessionGeneratesCurrentDateCandidate(t *testing.T) {
	now := time.Now()
	base := &datetimeSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeDateTime,
			EditingText:    "Trq",
			CandidateCount: 20,
		},
	}
	session := NewDateTimeSession(base)
	candidate, err := session.Candidate(7, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%d年%d月%d日", now.Year(), now.Month(), now.Day())
	if candidate.Generation != 7 || candidate.Row != 0 || candidate.Seat != 0 || candidate.Source != msimeengine.SourceGenerated || candidate.Text != want {
		t.Fatalf("candidate = %#v, want %q", candidate, want)
	}
}

func TestDateTimeSessionDelegatesStaleInvalidAndUnknownRequests(t *testing.T) {
	base := &datetimeSessionFake{
		fakeSession:  &fakeSession{},
		candidate:    msimeengine.InputCandidate{Text: "delegated"},
		candidateErr: errors.New("delegated error"),
		view:         msimeengine.InputView{Generation: 7, LocalMode: msimeengine.LocalModeDateTime, EditingText: "Trq", CandidateCount: 20},
	}
	session := NewDateTimeSession(base)
	for _, test := range []struct {
		name       string
		generation uint64
		row        uint32
	}{
		{name: "stale", generation: 6, row: 0},
		{name: "row", generation: 7, row: 20},
	} {
		candidate, err := session.Candidate(test.generation, test.row)
		if !errors.Is(err, base.candidateErr) || candidate.Text != "delegated" {
			t.Fatalf("%s candidate = %#v, %v", test.name, candidate, err)
		}
	}
	base.view.EditingText = "Tunknown"
	base.candidateErr = nil
	candidate, err := session.Candidate(7, 0)
	if err != nil || candidate.Text != "delegated" {
		t.Fatalf("unknown candidate = %#v, %v", candidate, err)
	}
}

func TestDateTimeSessionKeepsCandidatesJSONDelegated(t *testing.T) {
	base := &datetimeSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeDateTime,
			EditingText:    "Trq",
			CandidateCount: 20,
		},
	}
	session := NewDateTimeSession(base)
	rows, err := session.CandidatesJSON(0, 0)
	if err != nil || string(rows) != `{"delegated":true}` {
		t.Fatalf("candidates = %s, %v", rows, err)
	}
}
