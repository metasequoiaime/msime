// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"

	msimeengine "msime/engine-go"
)

// englishSession 接管专用英文中不会产生候选的 ASCII 守卫输入。
// 英文字母仍交给底层会话，以保留英文词典候选、在线候选和学习语义。
type englishSession struct {
	Session
	englishMode          bool
	temporaryEnglish     bool
	shiftEntry           bool
	uppercasePassthrough bool
}

// NewEnglishSession 在会话外接入专用英文的 Go 守卫 owner。
func NewEnglishSession(session Session) Session { return NewEnglishSessionWithHost(session, nil) }

// NewEnglishSessionWithHost 在会话外接入专用英文和临时英文入口的 Go owner。
func NewEnglishSessionWithHost(session Session, hostJSON []byte) Session {
	options := readTemporaryEnglishEntryOptions(hostJSON)
	return &englishSession{Session: session, temporaryEnglish: options.temporaryEnglish, shiftEntry: options.shiftEntry}
}

type temporaryEnglishEntryOptions struct {
	temporaryEnglish bool
	shiftEntry       bool
}

func (s *englishSession) Reload(document []byte) error {
	if err := s.Session.Reload(document); err != nil {
		return err
	}
	if document != nil {
		options := readTemporaryEnglishEntryOptions(document)
		s.temporaryEnglish = options.temporaryEnglish
		s.shiftEntry = options.shiftEntry
	}
	return nil
}

func (s *englishSession) SetMode(mode msimeengine.InputMode, value int64) (int64, error) {
	applied, err := s.Session.SetMode(mode, value)
	if err == nil && mode == msimeengine.InputModeEnglish {
		s.englishMode = applied != 0
	}
	return applied, err
}

func (s *englishSession) Focus(field msimeengine.Field) (msimeengine.InputResult, error) {
	result, err := s.Session.Focus(field)
	if err == nil && (field.Op == msimeengine.FocusOut || field.Op == msimeengine.FocusDeactivate) {
		s.englishMode = false
		s.uppercasePassthrough = false
	}
	return result, err
}

func (s *englishSession) Key(event msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	if !s.englishMode {
		view, err := s.Session.View()
		if err != nil {
			return msimeengine.InputResult{}, err
		}
		s.englishMode = view.Flags&msimeengine.ViewDedicatedEnglish != 0
	}
	if !s.englishMode {
		if result, handled := s.tryTemporaryEnglishEntry(event); handled {
			return result, nil
		}
	}
	if !s.englishMode || event.Modifiers&^msimeengine.InputKeyShift != 0 || event.Kind != msimeengine.InputKeyChar ||
		event.Codepoint < '0' || event.Codepoint > '9' {
		return s.Session.Key(event)
	}
	view, err := s.Session.View()
	if err != nil {
		return msimeengine.InputResult{}, err
	}
	return msimeengine.InputResult{
		Flags:      msimeengine.InputHandled,
		Generation: view.Generation,
		Caret:      view.PreeditCaret,
		Preedit:    view.Preedit,
	}, nil
}

func (s *englishSession) tryTemporaryEnglishEntry(event msimeengine.KeyEvent) (msimeengine.InputResult, bool) {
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
	if event.Codepoint != 'Y' || !s.temporaryEnglish || !s.shiftEntry {
		s.uppercasePassthrough = true
		return msimeengine.InputResult{Flags: msimeengine.InputAllowsFallback}, true
	}
	view, err := s.Session.View()
	if err != nil {
		return msimeengine.InputResult{}, false
	}
	if view.LocalMode != msimeengine.LocalModeNone || view.Preedit != "" || view.EditingText != "" || view.Conversion != "" || view.Flags&msimeengine.ViewDedicatedEnglish != 0 {
		return msimeengine.InputResult{}, false
	}
	result, err := s.Session.Key(event)
	if err == nil {
		s.uppercasePassthrough = false
	}
	return result, true
}

func readTemporaryEnglishEntryOptions(document []byte) temporaryEnglishEntryOptions {
	options := temporaryEnglishEntryOptions{temporaryEnglish: true, shiftEntry: true}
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
	if raw, ok := preferences["local_modes"]; ok && json.Unmarshal(raw, &modes) == nil {
		if value, ok := modes["temporary_english"]; ok {
			_ = json.Unmarshal(value, &options.temporaryEnglish)
		}
		if value, ok := modes["shift_letter_entry"]; ok {
			_ = json.Unmarshal(value, &options.shiftEntry)
		}
	}
	return options
}

func (s *englishSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeTemporaryEnglish || generation != view.Generation || row != 0 {
		return s.Session.Candidate(generation, row)
	}
	code := view.EditingText
	if len(code) < 2 || code[0] != 'Y' {
		return s.Session.Candidate(generation, row)
	}
	return msimeengine.InputCandidate{
		Generation: generation,
		Row:        0,
		Seat:       0,
		Source:     msimeengine.SourceGenerated,
		Text:       code[1:],
	}, nil
}

func (s *englishSession) CandidatesJSON(start, count uint32) (json.RawMessage, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeTemporaryEnglish || view.CandidateCount != 1 {
		return s.Session.CandidatesJSON(start, count)
	}
	code := view.EditingText
	if len(code) < 2 || code[0] != 'Y' || start > 0 || count > 1 {
		return s.Session.CandidatesJSON(start, count)
	}
	row := sessionCandidateSnapshotRow{Text: code[1:], Source: uint8(msimeengine.SourceGenerated), Highlighted: view.Highlighted == 0}
	row.ID.Index = 0
	return json.Marshal(sessionCandidateSnapshot{Generation: view.Generation, Candidates: []sessionCandidateSnapshotRow{row}})
}

var _ Session = (*englishSession)(nil)
