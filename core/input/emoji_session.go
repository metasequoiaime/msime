// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"

	msimeengine "msime/engine-go"
)

// NewEmojiSession 在 E/M 模式的候选读取边界接入 Go。资源查询和组字仍由底层 Engine 负责，Go 只把候选快照投影为输入会话候选。
func NewEmojiSession(session Session) Session { return NewEmojiSessionWithHost(session, nil) }

// NewEmojiSessionWithHost 在会话外接入表情和颜文字入口的 Go 门禁。
func NewEmojiSessionWithHost(session Session, hostJSON []byte) Session {
	options := readEmojiEntryOptions(hostJSON)
	return &emojiSession{Session: session, emoji: options.emoji, kaomoji: options.kaomoji, shiftEntry: options.shiftEntry}
}

type emojiSession struct {
	Session
	emoji                bool
	kaomoji              bool
	shiftEntry           bool
	uppercasePassthrough bool
}

func (s *emojiSession) Reload(document []byte) error {
	if err := s.Session.Reload(document); err != nil {
		return err
	}
	if document != nil {
		options := readEmojiEntryOptions(document)
		s.emoji, s.kaomoji, s.shiftEntry = options.emoji, options.kaomoji, options.shiftEntry
	}
	return nil
}

func (s *emojiSession) Focus(field msimeengine.Field) (msimeengine.InputResult, error) {
	result, err := s.Session.Focus(field)
	if err == nil && (field.Op == msimeengine.FocusOut || field.Op == msimeengine.FocusDeactivate) {
		s.uppercasePassthrough = false
	}
	return result, err
}

func (s *emojiSession) Key(event msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	if result, handled := s.tryEmojiEntry(event); handled {
		return result, nil
	}
	return s.Session.Key(event)
}

func (s *emojiSession) tryEmojiEntry(event msimeengine.KeyEvent) (msimeengine.InputResult, bool) {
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
	enabled := (event.Codepoint == 'E' && s.emoji) || (event.Codepoint == 'M' && s.kaomoji)
	if !enabled || !s.shiftEntry {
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

type emojiEntryOptions struct {
	emoji, kaomoji, shiftEntry bool
}

func readEmojiEntryOptions(document []byte) emojiEntryOptions {
	options := emojiEntryOptions{emoji: true, kaomoji: true, shiftEntry: true}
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
		if value, ok := modes["emoji"]; ok {
			_ = json.Unmarshal(value, &options.emoji)
		}
		if value, ok := modes["kaomoji"]; ok {
			_ = json.Unmarshal(value, &options.kaomoji)
		}
		if value, ok := modes["shift_letter_entry"]; ok {
			_ = json.Unmarshal(value, &options.shiftEntry)
		}
	}
	return options
}

func (s *emojiSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || generation != view.Generation || row >= view.CandidateCount ||
		(view.LocalMode != msimeengine.LocalModeEmoji && view.LocalMode != msimeengine.LocalModeKaomoji) {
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

func (s *emojiSession) CandidatesJSON(start, count uint32) (json.RawMessage, error) {
	view, err := s.Session.View()
	if err != nil || (view.LocalMode != msimeengine.LocalModeEmoji && view.LocalMode != msimeengine.LocalModeKaomoji) {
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

var _ Session = (*emojiSession)(nil)
