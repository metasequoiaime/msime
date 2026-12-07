// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"errors"
	"testing"

	msimeengine "msime/engine-go"
)

type tableSessionFake struct {
	*fakeSession
	view         msimeengine.InputView
	candidate    msimeengine.InputCandidate
	candidateErr error
}

func (s *tableSessionFake) View() (msimeengine.InputView, error) { return s.view, nil }

func (s *tableSessionFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	return s.candidate, s.candidateErr
}

func (s *tableSessionFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return json.RawMessage(`{"delegated":true}`), nil
}

func TestTableSessionGeneratesChaiziCandidate(t *testing.T) {
	base := &tableSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeChaizi,
			Scheme:         msimeengine.SchemeQuanpin,
			EditingText:    "Chuohuohuo",
			CandidateCount: 36,
		},
	}
	candidate, err := NewTableSession(base, nil).Candidate(7, 0)
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Generation != 7 || candidate.Row != 0 || candidate.Seat != 0 || candidate.Source != msimeengine.SourceGenerated || candidate.Text != "焱" || candidate.Code != "huo'huo'huo" {
		t.Fatalf("candidate = %#v", candidate)
	}
}

func TestTableSessionGeneratesSymbolCandidate(t *testing.T) {
	base := &tableSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     8,
			LocalMode:      msimeengine.LocalModeSymbol,
			EditingText:    "Sxl",
			CandidateCount: 200,
		},
	}
	candidate, err := NewTableSession(base, nil).Candidate(8, 0)
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Text != "α" || candidate.Source != msimeengine.SourceEmoji {
		t.Fatalf("candidate = %#v", candidate)
	}
}

func TestTableSessionDelegatesStaleInvalidAndUnmatchedRequests(t *testing.T) {
	base := &tableSessionFake{
		fakeSession:  &fakeSession{},
		candidate:    msimeengine.InputCandidate{Text: "delegated"},
		candidateErr: errors.New("delegated error"),
		view:         msimeengine.InputView{Generation: 7, LocalMode: msimeengine.LocalModeSymbol, EditingText: "Sxl", CandidateCount: 200},
	}
	session := NewTableSession(base, nil)
	for _, test := range []struct {
		name       string
		generation uint64
		row        uint32
	}{
		{name: "stale", generation: 6, row: 0},
		{name: "row", generation: 7, row: 200},
	} {
		candidate, err := session.Candidate(test.generation, test.row)
		if !errors.Is(err, base.candidateErr) || candidate.Text != "delegated" {
			t.Fatalf("%s candidate = %#v, %v", test.name, candidate, err)
		}
	}
	base.view.EditingText = "Sunknown"
	base.candidateErr = nil
	candidate, err := session.Candidate(7, 0)
	if err != nil || candidate.Text != "delegated" {
		t.Fatalf("unknown candidate = %#v, %v", candidate, err)
	}
}

func TestTableSessionKeepsCandidatesJSONDelegated(t *testing.T) {
	base := &tableSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeSymbol,
			EditingText:    "Sxl",
			CandidateCount: 200,
		},
	}
	rows, err := NewTableSession(base, nil).CandidatesJSON(0, 0)
	if err != nil || string(rows) != `{"delegated":true}` {
		t.Fatalf("candidates = %s, %v", rows, err)
	}
}

func TestTableSessionReloadsTraditionalOutput(t *testing.T) {
	base := &tableSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeChaizi,
			Scheme:         msimeengine.SchemeQuanpin,
			EditingText:    "Cyanyi",
			CandidateCount: 20,
		},
	}
	session := NewTableSession(base, nil)
	if err := session.Reload([]byte(`{"preferences":{"traditional_chinese_output":true}}`)); err != nil {
		t.Fatal(err)
	}
	candidate, err := session.Candidate(7, 6)
	if err != nil || candidate.Text != "謚" {
		t.Fatalf("traditional candidate = %#v, %v", candidate, err)
	}
	base.view.Generation++
	if err := session.Reload([]byte(`{"preferences":{"traditional_chinese_output":false}}`)); err != nil {
		t.Fatal(err)
	}
	base.view.Generation++
	candidate, err = session.Candidate(base.view.Generation, 6)
	if err != nil || candidate.Text != "誼" {
		t.Fatalf("simplified preference candidate = %#v, %v", candidate, err)
	}
}
