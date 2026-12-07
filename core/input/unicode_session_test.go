// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"errors"
	"testing"

	msimeengine "msime/engine-go"
)

type unicodeFakeSession struct {
	*fakeSession
	view         msimeengine.InputView
	candidate    msimeengine.InputCandidate
	candidateErr error
}

func (s *unicodeFakeSession) View() (msimeengine.InputView, error) { return s.view, nil }

func (s *unicodeFakeSession) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	return s.candidate, s.candidateErr
}

func (s *unicodeFakeSession) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return json.RawMessage(`{"delegated":true}`), nil
}

func TestUnicodeSessionGeneratesCandidateFromCurrentView(t *testing.T) {
	base := &unicodeFakeSession{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:  7,
			LocalMode:   msimeengine.LocalModeUnicode,
			EditingText: "U+41",
		},
	}
	session := NewUnicodeSession(base)
	candidate, err := session.Candidate(7, 0)
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Generation != 7 || candidate.Row != 0 || candidate.Seat != 0 || candidate.Source != msimeengine.SourceGenerated || candidate.Text != "A" || candidate.Code != "U+0041" {
		t.Fatalf("candidate = %#v", candidate)
	}
}

func TestUnicodeSessionDelegatesStaleAndInvalidRequests(t *testing.T) {
	base := &unicodeFakeSession{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:  7,
			LocalMode:   msimeengine.LocalModeUnicode,
			EditingText: "U41",
		},
		candidate:    msimeengine.InputCandidate{Text: "delegated"},
		candidateErr: errors.New("delegated error"),
	}
	session := NewUnicodeSession(base)
	for _, test := range []struct {
		name       string
		generation uint64
		row        uint32
		wantText   string
	}{
		{name: "stale", generation: 6, wantText: "delegated"},
		{name: "row", generation: 7, row: 1, wantText: "delegated"},
	} {
		candidate, err := session.Candidate(test.generation, test.row)
		if !errors.Is(err, base.candidateErr) || candidate.Text != test.wantText {
			t.Fatalf("%s candidate = %#v, %v", test.name, candidate, err)
		}
	}
	base.candidateErr = nil
	base.view.EditingText = "U110000"
	candidate, err := session.Candidate(7, 0)
	if err != nil || candidate.Text != "delegated" {
		t.Fatalf("invalid candidate = %#v, %v", candidate, err)
	}
}

func TestUnicodeSessionKeepsCandidatesJSONDelegated(t *testing.T) {
	base := &unicodeFakeSession{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:  7,
			LocalMode:   msimeengine.LocalModeUnicode,
			EditingText: "U41",
		},
	}
	session := NewUnicodeSession(base)
	rows, err := session.CandidatesJSON(0, 0)
	if err != nil || string(rows) != `{"delegated":true}` {
		t.Fatalf("candidates = %s, %v", rows, err)
	}
}
