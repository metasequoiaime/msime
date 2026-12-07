// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"

	msimeengine "msime/engine-go"
)

// NewJapaneseSession 在临时日文模式的候选读取边界接入 Go。日文模型查询和候选排序仍由 Engine 负责。
func NewJapaneseSession(session Session) Session { return NewJapaneseSessionWithHost(session, nil) }

// NewJapaneseSessionWithHost 在会话外接入临时日文入口的 Go 门禁。
func NewJapaneseSessionWithHost(session Session, hostJSON []byte) Session {
	options := readTemporaryJapaneseEntryOptions(hostJSON)
	return &japaneseSession{Session: session, temporaryJapanese: options.temporaryJapanese, shiftEntry: options.shiftEntry}
}

type japaneseSession struct {
	Session
	temporaryJapanese    bool
	shiftEntry           bool
	uppercasePassthrough bool
}

func (s *japaneseSession) Reload(document []byte) error {
	if err := s.Session.Reload(document); err != nil {
		return err
	}
	if document != nil {
		options := readTemporaryJapaneseEntryOptions(document)
		s.temporaryJapanese = options.temporaryJapanese
		s.shiftEntry = options.shiftEntry
	}
	return nil
}

func (s *japaneseSession) Focus(field msimeengine.Field) (msimeengine.InputResult, error) {
	result, err := s.Session.Focus(field)
	if err == nil && (field.Op == msimeengine.FocusOut || field.Op == msimeengine.FocusDeactivate) {
		s.uppercasePassthrough = false
	}
	return result, err
}

func (s *japaneseSession) Key(event msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	if result, handled := s.tryTemporaryJapaneseEntry(event); handled {
		return result, nil
	}
	return s.Session.Key(event)
}

func (s *japaneseSession) tryTemporaryJapaneseEntry(event msimeengine.KeyEvent) (msimeengine.InputResult, bool) {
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
	if event.Codepoint != 'R' || !s.temporaryJapanese || !s.shiftEntry {
		s.uppercasePassthrough = true
		return msimeengine.InputResult{Flags: msimeengine.InputAllowsFallback}, true
	}
	view, err := s.Session.View()
	if err != nil {
		return msimeengine.InputResult{}, false
	}
	if view.LocalMode != msimeengine.LocalModeNone || view.Preedit != "" || view.EditingText != "" || view.Conversion != "" || view.Flags&msimeengine.ViewDedicatedEnglish != 0 || (view.Scheme != msimeengine.SchemeQuanpin && view.Scheme != msimeengine.SchemeShuangpin) {
		return msimeengine.InputResult{}, false
	}
	result, err := s.Session.Key(event)
	if err == nil {
		s.uppercasePassthrough = false
	}
	return result, true
}

type temporaryJapaneseEntryOptions struct {
	temporaryJapanese bool
	shiftEntry        bool
}

func readTemporaryJapaneseEntryOptions(document []byte) temporaryJapaneseEntryOptions {
	options := temporaryJapaneseEntryOptions{temporaryJapanese: true, shiftEntry: true}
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
		if value, ok := modes["temporary_japanese"]; ok {
			_ = json.Unmarshal(value, &options.temporaryJapanese)
		}
		if value, ok := modes["shift_letter_entry"]; ok {
			_ = json.Unmarshal(value, &options.shiftEntry)
		}
	}
	return options
}

func (s *japaneseSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || generation != view.Generation || row >= view.CandidateCount || view.LocalMode != msimeengine.LocalModeTemporaryJapanese {
		return s.Session.Candidate(generation, row)
	}
	raw, err := s.Session.CandidatesJSON(0, 0)
	if err != nil {
		return s.Session.Candidate(generation, row)
	}
	if candidate, ok := readSessionCandidate(raw, generation, row); ok {
		return candidate, nil
	}
	return s.Session.Candidate(generation, row)
}

func (s *japaneseSession) CandidatesJSON(start, count uint32) (json.RawMessage, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeTemporaryJapanese {
		return s.Session.CandidatesJSON(start, count)
	}
	raw, err := s.Session.CandidatesJSON(0, 0)
	if err != nil {
		return s.Session.CandidatesJSON(start, count)
	}
	var snapshot sessionCandidateSnapshot
	if json.Unmarshal(raw, &snapshot) != nil || snapshot.Generation != view.Generation || len(snapshot.Candidates) != int(view.CandidateCount) {
		return s.Session.CandidatesJSON(start, count)
	}
	if start >= uint32(len(snapshot.Candidates)) {
		return json.Marshal(sessionCandidateSnapshot{Generation: view.Generation, Candidates: []sessionCandidateSnapshotRow{}})
	}
	end := uint32(len(snapshot.Candidates))
	if count != 0 && count < end-start {
		end = start + count
	}
	rows := make([]sessionCandidateSnapshotRow, 0, end-start)
	for index, row := range snapshot.Candidates[start:end] {
		row.Highlighted = start+uint32(index) == view.Highlighted
		rows = append(rows, row)
	}
	return json.Marshal(sessionCandidateSnapshot{Generation: view.Generation, Candidates: rows})
}

var _ Session = (*japaneseSession)(nil)
