// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	inputurl "msime/core/input/url"
	msimeengine "msime/engine-go"
)

// urlSession 接管网址模式达到长度上限后的确定性吞键规则。
// 网址候选、光标编辑和提交仍由底层会话维护。
type urlSession struct {
	Session
	active bool
}

// NewURLSession 在现有会话外接入网址长度守卫。
func NewURLSession(session Session) Session {
	owner := &urlSession{Session: session}
	owner.refresh()
	return owner
}

func (s *urlSession) Key(event msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	if s.active {
		view, err := s.Session.View()
		if err != nil {
			return msimeengine.InputResult{}, err
		}
		if view.LocalMode == msimeengine.LocalModeURL && len([]byte(view.Preedit)) >= inputurl.InputLimit && urlEventAccepted(event) {
			return msimeengine.InputResult{
				Flags:      msimeengine.InputHandled,
				Generation: view.Generation,
				Caret:      view.PreeditCaret,
				Preedit:    view.Preedit,
			}, nil
		}
	}
	result, err := s.Session.Key(event)
	if err != nil {
		return result, err
	}
	s.refresh()
	return result, nil
}

func (s *urlSession) Command(command msimeengine.InputCommand) (msimeengine.InputResult, error) {
	result, err := s.Session.Command(command)
	if err == nil {
		s.refresh()
	}
	return result, err
}

func (s *urlSession) Focus(field msimeengine.Field) (msimeengine.InputResult, error) {
	result, err := s.Session.Focus(field)
	if err == nil {
		s.refresh()
	}
	return result, err
}

func (s *urlSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeURL || generation != view.Generation || row >= uint32(view.CandidateCount) {
		return s.Session.Candidate(generation, row)
	}
	if row == 0 {
		return msimeengine.InputCandidate{
			Generation: generation,
			Row:        0,
			Seat:       0,
			Source:     msimeengine.SourceFallback,
			Text:       view.Preedit,
		}, nil
	}
	completions := append(inputurl.EmailCompletions(view.Preedit), inputurl.TLDCompletions(view.Preedit)...)
	index := int(row - 1)
	if index >= len(completions) {
		return s.Session.Candidate(generation, row)
	}
	return msimeengine.InputCandidate{
		Generation: generation,
		Row:        row,
		Seat:       row,
		Source:     msimeengine.SourceFallback,
		Text:       completions[index],
	}, nil
}

func (s *urlSession) refresh() {
	view, err := s.Session.View()
	s.active = err == nil && view.LocalMode == msimeengine.LocalModeURL
}

func urlEventAccepted(event msimeengine.KeyEvent) bool {
	if event.Modifiers&^msimeengine.InputKeyShift != 0 || event.Codepoint > 0xff {
		return false
	}
	if event.Kind != msimeengine.InputKeyChar && event.Kind != msimeengine.InputKeyPunct && event.Kind != msimeengine.InputKeyPunctASCII {
		return false
	}
	return inputurl.Accepts(byte(event.Codepoint))
}

var _ Session = (*urlSession)(nil)
