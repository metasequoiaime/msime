// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"strings"

	"msime/core/input/unicodequery"
	msimeengine "msime/engine-go"
)

// unicodeSession 由 Go 维护 Unicode 入口判断、十六进制编辑和候选读取。

// NewUnicodeSession 在已有会话外接入 Unicode 查询 owner，使用默认入口开关。
func NewUnicodeSession(session Session) Session { return NewUnicodeSessionWithHost(session, nil) }

// NewUnicodeSessionWithHost 在已有会话外接入 Unicode 查询 owner，并读取宿主入口开关。
func NewUnicodeSessionWithHost(session Session, hostJSON []byte) Session {
	options := readUnicodeEntryOptions(hostJSON)
	owner := &unicodeSession{Session: session, unicode: options.unicode, shiftEntry: options.shiftEntry}
	owner.syncView()
	return owner
}

type unicodeSession struct {
	Session
	active               bool
	generation           uint64
	editing              string
	unicode              bool
	shiftEntry           bool
	uppercasePassthrough bool
}

type unicodeEntryOptions struct {
	unicode    bool
	shiftEntry bool
}

func (s *unicodeSession) refreshDelegatedState() {
	view, err := s.Session.View()
	if err == nil && view.LocalMode != msimeengine.LocalModeUnicode {
		s.active = false
	}
}

func (s *unicodeSession) syncView() {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeUnicode {
		s.active = false
		return
	}
	s.active = true
	s.generation = view.Generation
	s.editing = view.EditingText
}

func (s *unicodeSession) View() (msimeengine.InputView, error) {
	view, err := s.Session.View()
	if err != nil || !s.active {
		return view, err
	}
	if view.LocalMode != msimeengine.LocalModeUnicode {
		s.active = false
		return view, nil
	}
	view.LocalMode = msimeengine.LocalModeUnicode
	view.Generation = s.generation
	view.EditingText = s.editing
	view.Preedit = s.editing
	view.PreeditCaret = uint32(len(s.editing))
	view.CandidateCount = 0
	if _, ok := unicodequery.Query(strings.TrimPrefix(s.editing, "U")); ok {
		view.CandidateCount = 1
	}
	return view, nil
}

func (s *unicodeSession) ViewJSON() (json.RawMessage, error) {
	raw, err := s.Session.ViewJSON()
	if err != nil || !s.active {
		return raw, err
	}
	var document map[string]any
	if json.Unmarshal(raw, &document) != nil {
		return raw, nil
	}
	result, ok := unicodequery.Query(strings.TrimPrefix(s.editing, "U"))
	document["local_mode"] = "unicode"
	document["editing_text"] = s.editing
	document["preedit"] = s.editing
	document["caret_position"] = len(s.editing)
	document["preedit_caret"] = len(s.editing)
	document["generation"] = s.generation
	document["candidates"] = []any{}
	if ok {
		document["candidate_list_open"] = true
		document["page"] = 0
		document["page_count"] = 1
		document["page_size"] = 1
		document["candidates"] = []any{map[string]any{
			"annotation":     "",
			"code":           result.Pinyin,
			"canonical_code": result.Pinyin,
			"corrected":      false,
			"fixed_position": 0,
			"highlighted":    true,
			"id":             map[string]any{"generation": s.generation, "index": 0},
			"source":         uint32(msimeengine.SourceGenerated),
			"text":           result.Text,
			"weight":         result.Weight,
		}}
	}
	encoded, marshalErr := json.Marshal(document)
	if marshalErr != nil {
		return raw, nil
	}
	return encoded, nil
}

func (s *unicodeSession) CandidatesJSON(start, count uint32) (json.RawMessage, error) {
	if !s.active {
		return s.Session.CandidatesJSON(start, count)
	}
	if start > 0 {
		return json.Marshal(sessionCandidateSnapshot{Generation: s.generation, Candidates: []sessionCandidateSnapshotRow{}})
	}
	result, ok := unicodequery.Query(strings.TrimPrefix(s.editing, "U"))
	if !ok {
		return json.Marshal(sessionCandidateSnapshot{Generation: s.generation, Candidates: []sessionCandidateSnapshotRow{}})
	}
	var candidate sessionCandidateSnapshotRow
	candidate.ID.Index = 0
	candidate.Text = result.Text
	candidate.Code = result.Pinyin
	candidate.Source = uint8(result.Source)
	candidate.Highlighted = true
	return json.Marshal(sessionCandidateSnapshot{Generation: s.generation, Candidates: []sessionCandidateSnapshotRow{candidate}})
}

func (s *unicodeSession) Key(event msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	if !s.active {
		if result, handled := s.tryUnicodeEntry(event); handled {
			return result, nil
		}
		result, err := s.Session.Key(event)
		if err == nil {
			s.syncView()
		}
		return result, err
	}
	if event.Kind != msimeengine.InputKeyChar && event.Kind != msimeengine.InputKeyPunct && event.Kind != msimeengine.InputKeyPunctASCII {
		result, err := s.Session.Key(event)
		if err == nil {
			s.refreshDelegatedState()
		}
		return result, err
	}
	if event.Modifiers&^msimeengine.InputKeyShift != 0 || event.Press&msimeengine.PressRepeat != 0 {
		result, err := s.Session.Key(event)
		if err == nil {
			s.refreshDelegatedState()
		}
		return result, err
	}
	key := event.Codepoint
	if !unicodeKeyAccepted(s.editing, key) {
		return s.commitRawAndReset()
	}
	s.editing += string(key)
	s.generation++
	return s.viewChanged(msimeengine.InputHandled), nil
}

func (s *unicodeSession) tryUnicodeEntry(event msimeengine.KeyEvent) (msimeengine.InputResult, bool) {
	if event.Kind != msimeengine.InputKeyChar || event.Press&msimeengine.PressRepeat != 0 {
		if event.Codepoint < 'A' || event.Codepoint > 'Z' {
			s.uppercasePassthrough = false
		}
		return msimeengine.InputResult{}, false
	}
	if event.Modifiers != msimeengine.InputKeyShift || event.Codepoint < 'A' || event.Codepoint > 'Z' {
		s.uppercasePassthrough = false
		return msimeengine.InputResult{}, false
	}
	if s.uppercasePassthrough {
		return msimeengine.InputResult{Flags: msimeengine.InputAllowsFallback}, true
	}
	if event.Codepoint != 'U' || !s.unicode || !s.shiftEntry {
		s.uppercasePassthrough = true
		return msimeengine.InputResult{Flags: msimeengine.InputAllowsFallback}, true
	}
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeNone || view.Preedit != "" || view.EditingText != "" || view.Flags&msimeengine.ViewDedicatedEnglish != 0 {
		return msimeengine.InputResult{}, false
	}
	if view.Scheme != msimeengine.SchemeQuanpin && view.Scheme != msimeengine.SchemeShuangpin && view.Scheme != msimeengine.SchemeWubi {
		s.uppercasePassthrough = true
		return msimeengine.InputResult{Flags: msimeengine.InputAllowsFallback, Generation: view.Generation}, true
	}
	result, err := s.Session.Key(event)
	if err == nil {
		s.syncView()
	}
	return result, true
}

func readUnicodeEntryOptions(document []byte) unicodeEntryOptions {
	options := unicodeEntryOptions{unicode: true, shiftEntry: true}
	if len(document) == 0 {
		return options
	}
	var envelope struct {
		Preferences map[string]json.RawMessage `json:"preferences"`
	}
	if json.Unmarshal(document, &envelope) != nil {
		return options
	}
	preferences := envelope.Preferences
	if raw, ok := preferences["doc"]; ok {
		var nested struct {
			Preferences map[string]json.RawMessage `json:"preferences"`
		}
		if json.Unmarshal(raw, &nested) == nil && nested.Preferences != nil {
			preferences = nested.Preferences
		}
	}
	var modes map[string]json.RawMessage
	if json.Unmarshal(preferences["local_modes"], &modes) != nil {
		return options
	}
	if raw, ok := modes["unicode"]; ok {
		_ = json.Unmarshal(raw, &options.unicode)
	}
	if raw, ok := modes["shift_letter_entry"]; ok {
		_ = json.Unmarshal(raw, &options.shiftEntry)
	}
	return options
}

func (s *unicodeSession) Command(command msimeengine.InputCommand) (msimeengine.InputResult, error) {
	if !s.active {
		result, err := s.Session.Command(command)
		if err == nil {
			s.syncView()
		}
		return result, err
	}
	switch command {
	case msimeengine.InputCommandBackspace:
		if len(s.editing) > 1 {
			s.editing = s.editing[:len(s.editing)-1]
			s.generation++
			return s.viewChanged(msimeengine.InputHandled), nil
		}
		return s.cancelAndReset()
	case msimeengine.InputCommandCancel:
		return s.cancelAndReset()
	case msimeengine.InputCommandCommitRaw, msimeengine.InputCommandCommitRawWithoutLearning:
		return s.commitRawAndReset()
	case msimeengine.InputCommandCommitCandidate:
		return s.selectUnicodeCandidate(0)
	default:
		result, err := s.Session.Command(command)
		if err == nil {
			s.refreshDelegatedState()
		}
		return result, err
	}
}

func (s *unicodeSession) Select(generation uint64, index uint32, op msimeengine.InputSelectOp, position int32) (msimeengine.InputResult, error) {
	if !s.active {
		result, err := s.Session.Select(generation, index, op, position)
		if err == nil {
			s.syncView()
		}
		return result, err
	}
	if generation != s.generation || index != 0 || op != msimeengine.InputSelect {
		result, err := s.Session.Select(generation, index, op, position)
		if err == nil {
			s.refreshDelegatedState()
		}
		return result, err
	}
	return s.selectUnicodeCandidate(0)
}

func (s *unicodeSession) Focus(field msimeengine.Field) (msimeengine.InputResult, error) {
	result, err := s.Session.Focus(field)
	if err == nil {
		if field.Op == msimeengine.FocusOut || field.Op == msimeengine.FocusDeactivate {
			s.syncView()
		} else if s.active {
			s.refreshDelegatedState()
		} else {
			s.syncView()
		}
	}
	return result, err
}

func (s *unicodeSession) Reload(document []byte) error {
	wasActive, oldGeneration, oldEditing := s.active, s.generation, s.editing
	if err := s.Session.Reload(document); err != nil {
		return err
	}
	s.syncView()
	if wasActive {
		view, err := s.Session.View()
		if err == nil && view.LocalMode == msimeengine.LocalModeUnicode {
			s.active, s.generation, s.editing = true, oldGeneration, oldEditing
		}
	}
	return nil
}

func (s *unicodeSession) selectUnicodeCandidate(row uint32) (msimeengine.InputResult, error) {
	if row != 0 {
		return s.Session.Select(s.generation, row, msimeengine.InputSelect, -1)
	}
	result, ok := unicodequery.Query(strings.TrimPrefix(s.editing, "U"))
	if !ok {
		return s.commitRawAndReset()
	}
	if _, err := s.Session.Command(msimeengine.InputCommandCancel); err != nil {
		return msimeengine.InputResult{}, err
	}
	commit := result.Text
	generation := s.generation
	s.active = false
	s.editing = ""
	return msimeengine.InputResult{
		Flags:           msimeengine.InputHandled | msimeengine.InputHasCommit | msimeengine.InputViewChanged,
		Generation:      generation,
		Commit:          commit,
		CommitSource:    msimeengine.CommitSourceSelection,
		CommitLocalMode: msimeengine.LocalModeUnicode,
	}, nil
}

func (s *unicodeSession) commitRawAndReset() (msimeengine.InputResult, error) {
	commit := s.editing
	generation := s.generation
	if _, err := s.Session.Command(msimeengine.InputCommandCancel); err != nil {
		return msimeengine.InputResult{}, err
	}
	s.active = false
	s.editing = ""
	return msimeengine.InputResult{
		Flags:        msimeengine.InputAllowsFallback | msimeengine.InputHasCommit | msimeengine.InputViewChanged,
		Generation:   generation,
		Commit:       commit,
		CommitSource: msimeengine.CommitSourceRaw,
	}, nil
}

func (s *unicodeSession) cancelAndReset() (msimeengine.InputResult, error) {
	if _, err := s.Session.Command(msimeengine.InputCommandCancel); err != nil {
		return msimeengine.InputResult{}, err
	}
	s.active = false
	s.editing = ""
	return msimeengine.InputResult{Flags: msimeengine.InputHandled | msimeengine.InputViewChanged, Generation: s.generation}, nil
}

func (s *unicodeSession) viewChanged(flags msimeengine.InputFlags) msimeengine.InputResult {
	return msimeengine.InputResult{Flags: flags | msimeengine.InputViewChanged, Generation: s.generation, Caret: uint32(len(s.editing)), Preedit: s.editing}
}

func unicodeKeyAccepted(editing string, key rune) bool {
	if key == '+' {
		return len(editing) == 1
	}
	if (key >= '0' && key <= '9') || (key >= 'a' && key <= 'f') || (key >= 'A' && key <= 'F') {
		return len(editing) >= 1 && len(strings.TrimPrefix(editing, "U+")) < 6
	}
	return false
}

func (s *unicodeSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	if s.active {
		if generation != s.generation || row != 0 {
			return s.Session.Candidate(generation, row)
		}
		result, ok := unicodequery.Query(strings.TrimPrefix(s.editing, "U"))
		if !ok {
			return s.Session.Candidate(generation, row)
		}
		return msimeengine.InputCandidate{Generation: generation, Row: 0, Seat: 0, Source: msimeengine.SourceGenerated, Text: result.Text, Code: result.Pinyin}, nil
	}
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeUnicode || row != 0 {
		return s.Session.Candidate(generation, row)
	}
	if generation != view.Generation {
		return s.Session.Candidate(generation, row)
	}
	result, ok := unicodequery.Query(strings.TrimPrefix(view.EditingText, "U"))
	if !ok {
		return s.Session.Candidate(generation, row)
	}
	return msimeengine.InputCandidate{
		Generation: generation,
		Row:        0,
		Seat:       0,
		Source:     msimeengine.SourceGenerated,
		Text:       result.Text,
		Code:       result.Pinyin,
	}, nil
}

var _ Session = (*unicodeSession)(nil)
