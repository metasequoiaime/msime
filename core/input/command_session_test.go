// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"errors"
	"testing"

	msimeengine "msime/engine-go"
)

type commandSessionFake struct {
	*fakeSession
	view         msimeengine.InputView
	candidate    msimeengine.InputCandidate
	candidateErr error
	tables       []byte
}

func (s *commandSessionFake) View() (msimeengine.InputView, error) { return s.view, nil }

func (s *commandSessionFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	return s.candidate, s.candidateErr
}

func (s *commandSessionFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return json.RawMessage(`{"delegated":true}`), nil
}

func (s *commandSessionFake) SetTables(document []byte) error {
	s.tables = append([]byte(nil), document...)
	return nil
}

func TestCommandSessionGeneratesBuiltinCandidate(t *testing.T) {
	base := &commandSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeCommand,
			EditingText:    "/rq",
			CandidateCount: 20,
		},
	}
	candidate, err := NewCommandSession(base, nil).Candidate(7, 0)
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Generation != 7 || candidate.Row != 0 || candidate.Seat != 0 || candidate.Source != msimeengine.SourceGenerated || candidate.Text == "" || candidate.Code != "rq" {
		t.Fatalf("candidate = %#v", candidate)
	}
}

func TestCommandSessionGeneratesTranslationCandidate(t *testing.T) {
	base := &commandSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     8,
			LocalMode:      msimeengine.LocalModeCommand,
			EditingText:    "/fyhello'world",
			CandidateCount: 1,
		},
	}
	candidate, err := NewCommandSession(base, nil).Candidate(8, 0)
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Text != "hello world" || candidate.Code != "fy" || candidate.Source != msimeengine.SourceGenerated {
		t.Fatalf("candidate = %#v", candidate)
	}
}

func TestCommandSessionDelegatesPluginAndInvalidRequests(t *testing.T) {
	base := &commandSessionFake{
		fakeSession:  &fakeSession{},
		candidate:    msimeengine.InputCandidate{Text: "delegated"},
		candidateErr: errors.New("delegated error"),
		view:         msimeengine.InputView{Generation: 7, LocalMode: msimeengine.LocalModeCommand, EditingText: "/weather12", CandidateCount: 1},
	}
	session := NewCommandSession(base, nil)
	candidate, err := session.Candidate(7, 0)
	if !errors.Is(err, base.candidateErr) || candidate.Text != "delegated" {
		t.Fatalf("plugin candidate = %#v, %v", candidate, err)
	}
	candidate, err = session.Candidate(6, 0)
	if !errors.Is(err, base.candidateErr) || candidate.Text != "delegated" {
		t.Fatalf("stale candidate = %#v, %v", candidate, err)
	}
}

func TestCommandSessionRefreshesCommandTableOnSetTables(t *testing.T) {
	base := &commandSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeCommand,
			EditingText:    "/fyhello",
			CandidateCount: 1,
		},
	}
	session := NewCommandSession(base, nil)
	if err := session.SetTables([]byte(`{"command_table":[{"trigger":"fyhello","title":"问候"}]}`)); err != nil {
		t.Fatal(err)
	}
	base.candidate = msimeengine.InputCandidate{Text: "delegated"}
	base.candidateErr = nil
	candidate, err := session.Candidate(7, 0)
	if err != nil || candidate.Text != "delegated" {
		t.Fatalf("table candidate = %#v, %v", candidate, err)
	}
}

func TestCommandSessionKeepsCandidatesJSONDelegated(t *testing.T) {
	base := &commandSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeCommand,
			EditingText:    "/rq",
			CandidateCount: 20,
		},
	}
	rows, err := NewCommandSession(base, nil).CandidatesJSON(0, 0)
	if err != nil || string(rows) != `{"delegated":true}` {
		t.Fatalf("candidates = %s, %v", rows, err)
	}
}
