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
	viewJSON     json.RawMessage
}

func (s *unicodeFakeSession) View() (msimeengine.InputView, error) { return s.view, nil }

func (s *unicodeFakeSession) Candidate(uint64, uint32) (msimeengine.InputCandidate, error) {
	return s.candidate, s.candidateErr
}

func (s *unicodeFakeSession) CandidatesJSON(uint32, uint32) (json.RawMessage, error) {
	return json.RawMessage(`{"delegated":true}`), nil
}

func (s *unicodeFakeSession) ViewJSON() (json.RawMessage, error) {
	if s.viewJSON != nil {
		return s.viewJSON, nil
	}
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

func TestUnicodeSessionUsesGoEntryOptionsBeforeNativeKey(t *testing.T) {
	base := &unicodeFakeSession{fakeSession: &fakeSession{}, view: msimeengine.InputView{Scheme: msimeengine.SchemeQuanpin}}
	session := NewUnicodeSessionWithHost(base, []byte(`{"preferences":{"local_modes":{"unicode":false}}}`))
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'U', Modifiers: msimeengine.InputKeyShift})
	if err != nil || result.Flags != msimeengine.InputAllowsFallback || len(base.keys) != 0 {
		t.Fatalf("disabled entry = %#v, keys = %#v, err = %v", result, base.keys, err)
	}
}

func TestUnicodeSessionAllowsSupportedNativeEntryAndBlocksUppercaseRun(t *testing.T) {
	base := &unicodeFakeSession{fakeSession: &fakeSession{}, view: msimeengine.InputView{Scheme: msimeengine.SchemeQuanpin}}
	session := NewUnicodeSession(base)
	first, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'U', Modifiers: msimeengine.InputKeyShift})
	if err != nil || len(base.keys) != 1 || first.Flags != 0 {
		t.Fatalf("entry = %#v, keys = %#v, err = %v", first, base.keys, err)
	}
	second, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'T', Modifiers: msimeengine.InputKeyShift})
	if err != nil || second.Flags != msimeengine.InputAllowsFallback || len(base.keys) != 1 {
		t.Fatalf("uppercase run = %#v, keys = %#v, err = %v", second, base.keys, err)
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
	invalidBase := &unicodeFakeSession{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 7, LocalMode: msimeengine.LocalModeUnicode, EditingText: "U110000"},
		candidate:   msimeengine.InputCandidate{Text: "delegated"},
	}
	candidate, err := NewUnicodeSession(invalidBase).Candidate(7, 0)
	if err != nil || candidate.Text != "delegated" {
		t.Fatalf("invalid candidate = %#v, %v", candidate, err)
	}
}

func TestUnicodeSessionProjectsCandidatesJSONAfterGoEditing(t *testing.T) {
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
	if err != nil {
		t.Fatal(err)
	}
	var snapshot sessionCandidateSnapshot
	if err := json.Unmarshal(rows, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Generation != 7 || len(snapshot.Candidates) != 1 || snapshot.Candidates[0].Text != "A" ||
		snapshot.Candidates[0].Code != "U+0041" || snapshot.Candidates[0].Source != uint8(msimeengine.SourceGenerated) ||
		!snapshot.Candidates[0].Highlighted {
		t.Fatalf("candidates = %s", rows)
	}
	rows, err = session.CandidatesJSON(1, 0)
	if err != nil || string(rows) != `{"generation":7,"candidates":[]}` {
		t.Fatalf("range = %s, %v", rows, err)
	}
}

func TestUnicodeSessionDelegatesCandidatesJSONWhenInactive(t *testing.T) {
	base := &unicodeFakeSession{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{LocalMode: msimeengine.LocalModeNone},
	}
	session := NewUnicodeSession(base)
	rows, err := session.CandidatesJSON(0, 0)
	if err != nil || string(rows) != `{"delegated":true}` {
		t.Fatalf("candidates = %s, %v", rows, err)
	}
}

func TestUnicodeSessionOwnsHexEditingAndSelectionAfterModeEntry(t *testing.T) {
	base := &unicodeFakeSession{
		fakeSession: &fakeSession{},
		view: msimeengine.InputView{
			Generation:  7,
			LocalMode:   msimeengine.LocalModeUnicode,
			EditingText: "U",
			Preedit:     "U",
		},
	}
	session := NewUnicodeSession(base)
	for _, key := range []rune{'4', '1'} {
		result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: key})
		if err != nil || result.Flags&msimeengine.InputHandled == 0 {
			t.Fatalf("key %q result=%#v err=%v", key, result, err)
		}
	}
	view, err := session.View()
	if err != nil || view.EditingText != "U41" || view.Generation != 9 || view.CandidateCount != 1 {
		t.Fatalf("view=%#v err=%v", view, err)
	}
	candidate, err := session.Candidate(9, 0)
	if err != nil || candidate.Text != "A" || candidate.Code != "U+0041" {
		t.Fatalf("candidate=%#v err=%v", candidate, err)
	}
	result, err := session.Select(9, 0, msimeengine.InputSelect, -1)
	if err != nil || result.Commit != "A" || result.Flags&msimeengine.InputHasCommit == 0 {
		t.Fatalf("selection=%#v err=%v", result, err)
	}
}

func TestUnicodeSessionBackspaceAndRejectedKeyCommitThroughGoOwner(t *testing.T) {
	base := &unicodeFakeSession{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 3, LocalMode: msimeengine.LocalModeUnicode, EditingText: "U4"},
	}
	session := NewUnicodeSession(base)
	if _, err := session.Command(msimeengine.InputCommandBackspace); err != nil {
		t.Fatal(err)
	}
	view, err := session.View()
	if err != nil || view.EditingText != "U" {
		t.Fatalf("after backspace view=%#v err=%v", view, err)
	}
	result, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: 'g'})
	if err != nil || result.Commit != "U" || result.Flags&msimeengine.InputHasCommit == 0 {
		t.Fatalf("rejected key=%#v err=%v", result, err)
	}
}

func TestUnicodeSessionProjectsViewJSONAfterGoEditing(t *testing.T) {
	base := &unicodeFakeSession{
		fakeSession: &fakeSession{},
		view:        msimeengine.InputView{Generation: 7, LocalMode: msimeengine.LocalModeUnicode, EditingText: "U"},
		viewJSON:    json.RawMessage(`{"local_mode":"unicode","candidates":[]}`),
	}
	session := NewUnicodeSession(base)
	if _, err := session.Key(msimeengine.KeyEvent{Kind: msimeengine.InputKeyChar, Codepoint: '4'}); err != nil {
		t.Fatal(err)
	}
	raw, err := session.ViewJSON()
	if err != nil {
		t.Fatal(err)
	}
	var view map[string]any
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	if view["editing_text"] != "U4" || view["preedit"] != "U4" || view["local_mode"] != "unicode" {
		t.Fatalf("view = %s", raw)
	}
	rows, ok := view["candidates"].([]any)
	if !ok || len(rows) != 1 || rows[0].(map[string]any)["text"] != "\x04" {
		t.Fatalf("candidates = %s", raw)
	}
}
