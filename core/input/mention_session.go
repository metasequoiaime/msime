// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"sync"

	"msime/core/input/mention"
	msimeengine "msime/engine-go"
)

// mentionSession 接管 @ 模式的名单和内置地点候选，状态仍由底层会话维护。
type mentionSession struct {
	Session
	mu             sync.Mutex
	entries        []mention.Entry
	places         bool
	mentionEnabled bool
}

// NewMentionSession 在已有会话外接入 @ 模式的 Go 查询 owner。
func NewMentionSession(session Session, hostJSON, tablesJSON []byte) Session {
	owner := &mentionSession{Session: session, places: readMentionPlaces(hostJSON), mentionEnabled: readMentionEntryEnabled(hostJSON)}
	owner.entries = readMentionEntries(tablesJSON)
	return owner
}

func (s *mentionSession) Reload(document []byte) error {
	if err := s.Session.Reload(document); err != nil {
		return err
	}
	if document == nil {
		return nil
	}
	s.mu.Lock()
	s.places = readMentionPlaces(document)
	s.mentionEnabled = readMentionEntryEnabled(document)
	s.mu.Unlock()
	return nil
}

func (s *mentionSession) Key(event msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	if (event.Kind == msimeengine.InputKeyChar || event.Kind == msimeengine.InputKeyPunct || event.Kind == msimeengine.InputKeyPunctASCII) && event.Codepoint == '@' && event.Modifiers == 0 && event.Press&msimeengine.PressRepeat == 0 {
		view, err := s.Session.View()
		if err != nil {
			return msimeengine.InputResult{}, err
		}
		if view.LocalMode == msimeengine.LocalModeNone && view.EditingText == "" && view.Preedit == "" && !s.mentionEnabled {
			return msimeengine.InputResult{Flags: msimeengine.InputAllowsFallback, Generation: view.Generation, Caret: view.PreeditCaret, Preedit: view.Preedit}, nil
		}
	}
	return s.Session.Key(event)
}

func (s *mentionSession) SetTables(document []byte) error {
	if err := s.Session.SetTables(document); err != nil {
		return err
	}
	s.mu.Lock()
	s.entries = readMentionEntries(document)
	s.mu.Unlock()
	return nil
}

func (s *mentionSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeMention || generation != view.Generation || row >= uint32(view.CandidateCount) {
		return s.Session.Candidate(generation, row)
	}
	code := view.EditingText
	if len(code) < 2 || code[0] != '@' {
		return s.Session.Candidate(generation, row)
	}
	results, ok := s.results(code[1:])
	if !ok || int(row) >= len(results) {
		return s.Session.Candidate(generation, row)
	}
	result := results[row]
	return msimeengine.InputCandidate{
		Generation: generation,
		Row:        row,
		Seat:       row,
		Source:     msimeengine.Source(result.Source),
		Text:       result.Text,
		Code:       result.Code,
		Annotation: result.Annotation,
	}, nil
}

func (s *mentionSession) CandidatesJSON(start, count uint32) (json.RawMessage, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeMention {
		return s.Session.CandidatesJSON(start, count)
	}
	code := view.EditingText
	if len(code) < 2 || code[0] != '@' {
		return s.Session.CandidatesJSON(start, count)
	}
	results, ok := s.results(code[1:])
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
		candidate := sessionCandidateSnapshotRow{Text: result.Text, Code: result.Code, Annotation: result.Annotation, Source: uint8(result.Source), Highlighted: start+uint32(index) == view.Highlighted}
		candidate.ID.Index = uint64(start) + uint64(index)
		rows = append(rows, candidate)
	}
	return json.Marshal(sessionCandidateSnapshot{Generation: view.Generation, Candidates: rows})
}

func (s *mentionSession) results(code string) ([]mention.Result, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]mention.Result(nil), mention.QueryWithPlaces(code, s.entries, s.places)...), true
}

func readMentionEntries(document []byte) []mention.Entry {
	var envelope struct {
		MentionEntries []mention.Entry `json:"mention_entries"`
	}
	if json.Unmarshal(document, &envelope) != nil {
		return nil
	}
	return mention.UsableTable(envelope.MentionEntries)
}

func readMentionPlaces(document []byte) bool {
	var envelope struct {
		Preferences map[string]json.RawMessage `json:"preferences"`
	}
	if json.Unmarshal(document, &envelope) != nil {
		return false
	}
	var modes struct {
		MentionPlaces bool `json:"mention_places"`
	}
	if json.Unmarshal(envelope.Preferences["local_modes"], &modes) == nil && modes.MentionPlaces {
		return true
	}
	return false
}

func readMentionEntryEnabled(document []byte) bool {
	var envelope struct {
		Preferences map[string]json.RawMessage `json:"preferences"`
	}
	if json.Unmarshal(document, &envelope) != nil {
		return true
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
	var modes struct {
		Mention *bool `json:"mention"`
	}
	if json.Unmarshal(preferences["local_modes"], &modes) != nil || modes.Mention == nil {
		return false
	}
	return *modes.Mention
}

var _ Session = (*mentionSession)(nil)
