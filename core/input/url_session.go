// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"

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
	results, ok := s.results(view)
	if !ok || int(row) >= len(results) {
		return s.Session.Candidate(generation, row)
	}
	return results[row], nil
}

func (s *urlSession) CandidatesJSON(start, count uint32) (json.RawMessage, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeURL {
		return s.Session.CandidatesJSON(start, count)
	}
	results, ok := s.results(view)
	if !ok || len(results) != int(view.CandidateCount) {
		return s.Session.CandidatesJSON(start, count)
	}
	if start >= uint32(len(results)) {
		return json.Marshal(sessionCandidateSnapshot{Generation: view.Generation, Candidates: []sessionCandidateSnapshotRow{}})
	}
	end := uint32(len(results))
	if count != 0 && count < end-start {
		end = start + count
	}
	rows := make([]sessionCandidateSnapshotRow, 0, end-start)
	for index, result := range results[start:end] {
		candidate := sessionCandidateSnapshotRow{Text: result.Text, Source: uint8(result.Source), Highlighted: start+uint32(index) == view.Highlighted}
		candidate.ID.Index = uint64(start) + uint64(index)
		rows = append(rows, candidate)
	}
	return json.Marshal(sessionCandidateSnapshot{Generation: view.Generation, Candidates: rows})
}

func (s *urlSession) results(view msimeengine.InputView) ([]msimeengine.InputCandidate, bool) {
	if view.LocalMode != msimeengine.LocalModeURL {
		return nil, false
	}
	results := []msimeengine.InputCandidate{{
		Generation: view.Generation,
		Row:        0,
		Seat:       0,
		Source:     msimeengine.SourceFallback,
		Text:       view.Preedit,
	}}
	completions := append(inputurl.EmailCompletions(view.Preedit), inputurl.TLDCompletions(view.Preedit)...)
	for index, text := range completions {
		row := uint32(index + 1)
		results = append(results, msimeengine.InputCandidate{
			Generation: view.Generation,
			Row:        row,
			Seat:       row,
			Source:     msimeengine.SourceFallback,
			Text:       text,
		})
	}
	return results, true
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
