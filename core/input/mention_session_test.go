// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"errors"
	"testing"

	msimeengine "msime/engine-go"
)

type mentionSessionFake struct {
	*fakeSession
	view         msimeengine.InputView
	candidate    msimeengine.InputCandidate
	candidateErr error
}

func (s *mentionSessionFake) View() (msimeengine.InputView, error) { return s.view, nil }

func (s *mentionSessionFake) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	return s.candidate, s.candidateErr
}

func (s *mentionSessionFake) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return json.RawMessage(`{"delegated":true}`), nil
}

func TestMentionSessionGeneratesNameCandidate(t *testing.T) {
	base := &mentionSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeMention,
			EditingText:    "@zs",
			CandidateCount: 1,
		},
	}
	session := NewMentionSession(base, nil, []byte(`{"mention_entries":[{"text":"张三","key":"zhang'san"}]}`))
	candidate, err := session.Candidate(7, 0)
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Generation != 7 || candidate.Source != msimeengine.SourceGenerated || candidate.Text != "张三" || candidate.Code != "zhang'san" {
		t.Fatalf("candidate = %#v", candidate)
	}
}

func TestMentionSessionDelegatesEnabledEntry(t *testing.T) {
	base := &mentionSessionFake{fakeSession: &fakeSession{}, view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewMentionSession(base, []byte(`{"preferences":{"local_modes":{"mention":true}}}`), nil)
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '@'}); err != nil {
		t.Fatal(err)
	}
	if len(base.keys) != 1 {
		t.Fatalf("entry calls = %d", len(base.keys))
	}
}

func TestMentionSessionBlocksDisabledEntry(t *testing.T) {
	base := &mentionSessionFake{fakeSession: &fakeSession{}, view: msimeengine.InputView{Flags: msimeengine.ViewFocused}}
	session := NewMentionSession(base, []byte(`{"preferences":{"local_modes":{"mention":false}}}`), nil)
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyPunct, Codepoint: '@'})
	if err != nil || result.Flags != msimeengine.InputAllowsFallback || len(base.keys) != 0 {
		t.Fatalf("disabled entry = %#v, keys = %d, err = %v", result, len(base.keys), err)
	}
}

func TestMentionSessionGeneratesPlacesAndDelegatesStaleAndUnknownRows(t *testing.T) {
	base := &mentionSessionFake{
		fakeSession:  &fakeSession{},
		candidate:    msimeengine.InputCandidate{Text: "delegated"},
		candidateErr: errors.New("delegated error"),
		view:         msimeengine.InputView{Generation: 7, LocalMode: msimeengine.LocalModeMention, EditingText: "@bj", CandidateCount: 1},
	}
	places := []byte(`{"preferences":{"local_modes":{"mention_places":true}}}`)
	session := NewMentionSession(base, places, []byte(`{"mention_entries":[{"text":"张三","key":"zs"}]}`))
	candidate, err := session.Candidate(7, 0)
	if err != nil || candidate.Text != "北京市" || candidate.Annotation != "" {
		t.Fatalf("places candidate = %#v, %v", candidate, err)
	}
	candidate, err = session.Candidate(6, 0)
	if !errors.Is(err, base.candidateErr) || candidate.Text != "delegated" {
		t.Fatalf("stale candidate = %#v, %v", candidate, err)
	}
}

func TestMentionSessionProjectsCandidatesJSON(t *testing.T) {
	base := &mentionSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeMention,
			EditingText:    "@zs",
			CandidateCount: 1,
		},
	}
	session := NewMentionSession(base, nil, []byte(`{"mention_entries":[{"text":"张三","key":"zs"}]}`))
	rows, err := session.CandidatesJSON(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot sessionCandidateSnapshot
	if err := json.Unmarshal(rows, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Generation != 7 || len(snapshot.Candidates) != 1 || snapshot.Candidates[0].Text != "张三" {
		t.Fatalf("candidates = %s", rows)
	}
	rows, err = session.CandidatesJSON(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rows, &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Candidates) != 0 {
		t.Fatalf("range = %s", rows)
	}
}

func TestMentionSessionKeepsCandidatesJSONDelegatedWhenRowsDiffer(t *testing.T) {
	base := &mentionSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeMention,
			EditingText:    "@zs",
			CandidateCount: 2,
		},
	}
	rows, err := NewMentionSession(base, nil, []byte(`{"mention_entries":[{"text":"张三","key":"zs"}]}`)).CandidatesJSON(0, 0)
	if err != nil || string(rows) != `{"delegated":true}` {
		t.Fatalf("delegated = %s, %v", rows, err)
	}
}

func TestMentionSessionReloadsPlacePreference(t *testing.T) {
	base := &mentionSessionFake{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:     7,
			LocalMode:      msimeengine.LocalModeMention,
			EditingText:    "@bj",
			CandidateCount: 1,
		},
		candidate: msimeengine.InputCandidate{Text: "delegated"},
	}
	session := NewMentionSession(base, nil, nil)
	if err := session.Reload([]byte(`{"preferences":{"local_modes":{"mention_places":true}}}`)); err != nil {
		t.Fatal(err)
	}
	candidate, err := session.Candidate(7, 0)
	if err != nil || candidate.Text != "北京市" {
		t.Fatalf("enabled candidate = %#v, %v", candidate, err)
	}
	base.view.Generation++
	if err := session.Reload([]byte(`{"preferences":{"local_modes":{"mention_places":false}}}`)); err != nil {
		t.Fatal(err)
	}
	base.view.Generation++
	candidate, err = session.Candidate(base.view.Generation, 0)
	if err != nil || candidate.Text != "delegated" {
		t.Fatalf("disabled candidate = %#v, %v", candidate, err)
	}
}
