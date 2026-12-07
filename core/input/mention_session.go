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
	mu      sync.Mutex
	entries []mention.Entry
	places  bool
}

// NewMentionSession 在已有会话外接入 @ 模式的 Go 查询 owner。
func NewMentionSession(session Session, hostJSON, tablesJSON []byte) Session {
	owner := &mentionSession{Session: session, places: readMentionPlaces(hostJSON)}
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
	s.mu.Unlock()
	return nil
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
	s.mu.Lock()
	defer s.mu.Unlock()
	results := mention.QueryWithPlaces(code[1:], s.entries, s.places)
	if int(row) >= len(results) {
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

var _ Session = (*mentionSession)(nil)
