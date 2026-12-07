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
	englishMode bool
}

// NewEnglishSession 在会话外接入专用英文的 Go 守卫 owner。
func NewEnglishSession(session Session) Session {
	return &englishSession{Session: session}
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
