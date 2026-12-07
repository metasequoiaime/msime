// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"

	"msime/core/input/expression"
	"msime/core/input/units"
	msimeengine "msime/engine-go"
)

// expressionSession 接管 V 模式的无状态候选查询，输入状态和提交仍由底层会话维护。
type expressionSession struct {
	Session
	expressionEnabled    bool
	shiftEntry           bool
	uppercasePassthrough bool
}

type expressionCandidate struct {
	text   string
	source msimeengine.Source
}

// NewExpressionSession 在已有会话外接入 V 模式的 Go 查询 owner。
func NewExpressionSession(session Session) Session { return NewExpressionSessionWithHost(session, nil) }

// NewExpressionSessionWithHost 在会话外接入表达式模式入口的 Go 门禁。
func NewExpressionSessionWithHost(session Session, hostJSON []byte) Session {
	options := readExpressionEntryOptions(hostJSON)
	return &expressionSession{Session: session, expressionEnabled: options.expression, shiftEntry: options.shiftEntry}
}

func (s *expressionSession) Reload(document []byte) error {
	if err := s.Session.Reload(document); err != nil {
		return err
	}
	if document != nil {
		options := readExpressionEntryOptions(document)
		s.expressionEnabled, s.shiftEntry = options.expression, options.shiftEntry
	}
	return nil
}

func (s *expressionSession) Focus(field msimeengine.Field) (msimeengine.InputResult, error) {
	result, err := s.Session.Focus(field)
	if err == nil && (field.Op == msimeengine.FocusOut || field.Op == msimeengine.FocusDeactivate) {
		s.uppercasePassthrough = false
	}
	return result, err
}

func (s *expressionSession) Key(event msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	if result, handled := s.tryExpressionEntry(event); handled {
		return result, nil
	}
	return s.Session.Key(event)
}

func (s *expressionSession) tryExpressionEntry(event msimeengine.KeyEvent) (msimeengine.InputResult, bool) {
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
	if event.Codepoint != 'V' || !s.expressionEnabled || !s.shiftEntry {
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

type expressionEntryOptions struct {
	expression bool
	shiftEntry bool
}

func readExpressionEntryOptions(document []byte) expressionEntryOptions {
	options := expressionEntryOptions{shiftEntry: true}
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
		if value, ok := modes["expression"]; ok {
			_ = json.Unmarshal(value, &options.expression)
		}
		if value, ok := modes["shift_letter_entry"]; ok {
			_ = json.Unmarshal(value, &options.shiftEntry)
		}
	}
	return options
}

func (s *expressionSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeExpression || generation != view.Generation {
		return s.Session.Candidate(generation, row)
	}
	if row >= uint32(view.CandidateCount) {
		return s.Session.Candidate(generation, row)
	}
	code := view.EditingText
	if len(code) == 0 || code[0] != 'V' {
		return s.Session.Candidate(generation, row)
	}
	results := expressionCandidates(code[1:])
	if int(row) >= len(results) {
		return s.Session.Candidate(generation, row)
	}
	result := results[row]
	return msimeengine.InputCandidate{
		Generation: generation,
		Row:        row,
		Seat:       row,
		Source:     result.source,
		Text:       result.text,
	}, nil
}

func (s *expressionSession) CandidatesJSON(start, count uint32) (json.RawMessage, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeExpression {
		return s.Session.CandidatesJSON(start, count)
	}
	code := view.EditingText
	if len(code) == 0 || code[0] != 'V' {
		return s.Session.CandidatesJSON(start, count)
	}
	results := expressionCandidates(code[1:])
	if len(results) != int(view.CandidateCount) {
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
		candidate := sessionCandidateSnapshotRow{Text: result.text, Source: uint8(result.source), Highlighted: start+uint32(index) == view.Highlighted}
		candidate.ID.Index = uint64(start) + uint64(index)
		rows = append(rows, candidate)
	}
	return json.Marshal(sessionCandidateSnapshot{Generation: view.Generation, Candidates: rows})
}

func expressionCandidates(code string) []expressionCandidate {
	results := make([]expressionCandidate, 0)
	for _, result := range units.Query(code) {
		results = append(results, expressionCandidate{text: result.Text, source: msimeengine.Source(result.Source)})
	}
	if len(results) == 0 {
		for _, result := range expression.Query(code) {
			results = append(results, expressionCandidate{text: result.Text, source: msimeengine.Source(result.Source)})
		}
	}
	return results
}

var _ Session = (*expressionSession)(nil)
