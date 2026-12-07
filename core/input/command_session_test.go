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

func TestCommandSessionDelegatesEnabledEntry(t *testing.T) {
	base := &commandSessionFake{fakeSession: &fakeSession{}, view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewCommandSession(base, nil)
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '/'}); err != nil {
		t.Fatal(err)
	}
	if len(base.keys) != 1 {
		t.Fatalf("entry calls = %d", len(base.keys))
	}
}

func TestCommandSessionBlocksDisabledEntry(t *testing.T) {
	base := &commandSessionFake{fakeSession: &fakeSession{}, view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewCommandSessionWithHost(base, nil, []byte(`{"preferences":{"local_modes":{"command":false}}}`))
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '/'})
	if err != nil || result.Flags != msimeengine.InputAllowsFallback || len(base.keys) != 0 {
		t.Fatalf("disabled entry = %#v, keys = %d, err = %v", result, len(base.keys), err)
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

func TestCommandSessionProjectsCandidatesJSON(t *testing.T) {
	base := &commandSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeCommand,
			EditingText:    "/rq",
			CandidateCount: 1,
			Highlighted:    0,
		},
	}
	session := NewCommandSession(base, nil)
	base.view.EditingText = "/fyhello'world"
	rows, err := session.CandidatesJSON(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot sessionCandidateSnapshot
	if err := json.Unmarshal(rows, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Generation != 7 || len(snapshot.Candidates) != 1 || snapshot.Candidates[0].Text != "hello world" || snapshot.Candidates[0].Code != "fy" {
		t.Fatalf("candidates = %s", rows)
	}
}

func TestCommandSessionKeepsCandidatesJSONDelegatedWhenRowsDiffer(t *testing.T) {
	base := &commandSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeCommand,
			EditingText:    "/rq",
			CandidateCount: 21,
		},
	}
	rows, err := NewCommandSession(base, nil).CandidatesJSON(0, 0)
	if err != nil || string(rows) != `{"delegated":true}` {
		t.Fatalf("delegated = %s, %v", rows, err)
	}
}
