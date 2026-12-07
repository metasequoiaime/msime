// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"

	"msime/core/input/chaizi"
	"msime/core/input/symbol"
	msimeengine "msime/engine-go"
)

// tableSession 接管 C/S 模式的固定表候选查询，输入状态和提交仍由底层会话维护。
type tableSession struct {
	Session
	traditionalOutput    bool
	dateTime             bool
	quickPhrase          bool
	symbol               bool
	chaizi               *bool
	shiftEntry           bool
	uppercasePassthrough bool
}

type tableCandidate struct {
	text   string
	code   string
	source msimeengine.Source
}

// NewTableSession 在已有会话外接入 C/S 模式的 Go 查询 owner。
func NewTableSession(session Session, hostJSON []byte) Session {
	options := readTableEntryOptions(hostJSON)
	return &tableSession{Session: session, traditionalOutput: readTraditionalOutput(hostJSON), dateTime: options.dateTime, quickPhrase: options.quickPhrase, symbol: options.symbol, chaizi: options.chaizi, shiftEntry: options.shiftEntry}
}

func (s *tableSession) Reload(document []byte) error {
	if err := s.Session.Reload(document); err != nil {
		return err
	}
	if document != nil {
		s.traditionalOutput = readTraditionalOutput(document)
		options := readTableEntryOptions(document)
		s.dateTime, s.quickPhrase, s.symbol, s.chaizi, s.shiftEntry = options.dateTime, options.quickPhrase, options.symbol, options.chaizi, options.shiftEntry
	}
	return nil
}

func (s *tableSession) Focus(field msimeengine.Field) (msimeengine.InputResult, error) {
	result, err := s.Session.Focus(field)
	if err == nil && (field.Op == msimeengine.FocusOut || field.Op == msimeengine.FocusDeactivate) {
		s.uppercasePassthrough = false
	}
	return result, err
}

func (s *tableSession) Key(event msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	if result, handled := s.tryTableModeEntry(event); handled {
		return result, nil
	}
	return s.Session.Key(event)
}

func (s *tableSession) tryTableModeEntry(event msimeengine.KeyEvent) (msimeengine.InputResult, bool) {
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
	enabled, known := map[rune]bool{'T': s.dateTime, 'K': s.quickPhrase, 'S': s.symbol}[event.Codepoint]
	if event.Codepoint == 'C' && s.chaizi != nil {
		enabled, known = *s.chaizi, true
	}
	if !known {
		return msimeengine.InputResult{}, false
	}
	if !enabled || !s.shiftEntry {
		s.uppercasePassthrough = true
		return msimeengine.InputResult{Flags: msimeengine.InputAllowsFallback}, true
	}
	view, err := s.Session.View()
	if err != nil {
		return msimeengine.InputResult{}, false
	}
	if view.LocalMode != msimeengine.LocalModeNone || view.Preedit != "" || view.EditingText != "" || view.Conversion != "" || view.Flags&msimeengine.ViewDedicatedEnglish != 0 || (view.Scheme != msimeengine.SchemeQuanpin && view.Scheme != msimeengine.SchemeShuangpin && view.Scheme != msimeengine.SchemeWubi) {
		return msimeengine.InputResult{}, false
	}
	result, err := s.Session.Key(event)
	if err == nil {
		s.uppercasePassthrough = false
	}
	return result, true
}

type tableEntryOptions struct {
	dateTime, quickPhrase, symbol, shiftEntry bool
	chaizi                                    *bool
}

func readTableEntryOptions(document []byte) tableEntryOptions {
	options := tableEntryOptions{dateTime: true, quickPhrase: true, symbol: true, shiftEntry: true}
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
		if value, ok := modes["date_time"]; ok {
			_ = json.Unmarshal(value, &options.dateTime)
		}
		if value, ok := modes["quick_phrase"]; ok {
			_ = json.Unmarshal(value, &options.quickPhrase)
		}
		if value, ok := modes["symbol"]; ok {
			_ = json.Unmarshal(value, &options.symbol)
		}
		if value, ok := modes["chaizi"]; ok {
			var enabled bool
			if json.Unmarshal(value, &enabled) == nil {
				options.chaizi = &enabled
			}
		}
		if value, ok := modes["shift_letter_entry"]; ok {
			_ = json.Unmarshal(value, &options.shiftEntry)
		}
	}
	return options
}

func (s *tableSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || generation != view.Generation || row >= uint32(view.CandidateCount) {
		return s.Session.Candidate(generation, row)
	}
	results, ok := s.results(view)
	if !ok || int(row) >= len(results) {
		return s.Session.Candidate(generation, row)
	}
	result := results[row]
	return msimeengine.InputCandidate{
		Generation: generation,
		Row:        row,
		Seat:       row,
		Source:     result.source,
		Text:       result.text,
		Code:       result.code,
	}, nil
}

func (s *tableSession) CandidatesJSON(start, count uint32) (json.RawMessage, error) {
	view, err := s.Session.View()
	if err != nil {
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
		candidate := sessionCandidateSnapshotRow{Text: result.text, Code: result.code, Source: uint8(result.source), Highlighted: start+uint32(index) == view.Highlighted}
		candidate.ID.Index = uint64(start) + uint64(index)
		rows = append(rows, candidate)
	}
	return json.Marshal(sessionCandidateSnapshot{Generation: view.Generation, Candidates: rows})
}

func (s *tableSession) results(view msimeengine.InputView) ([]tableCandidate, bool) {
	if len(view.EditingText) < 2 {
		return nil, false
	}
	code := view.EditingText[1:]
	switch {
	case view.LocalMode == msimeengine.LocalModeChaizi && (view.Scheme == msimeengine.SchemeQuanpin || view.Scheme == msimeengine.SchemeWubi):
		rows := chaizi.Query(code, s.traditionalOutput)
		results := make([]tableCandidate, len(rows))
		for index, row := range rows {
			results[index] = tableCandidate{text: row.Text, code: row.Pinyin, source: msimeengine.Source(row.Source)}
		}
		return results, true
	case view.LocalMode == msimeengine.LocalModeSymbol:
		rows := symbol.Query(code)
		results := make([]tableCandidate, len(rows))
		for index, row := range rows {
			results[index] = tableCandidate{text: row.Text, source: msimeengine.Source(row.Source)}
		}
		return results, true
	default:
		return nil, false
	}
}

func readTraditionalOutput(document []byte) bool {
	var envelope struct {
		Preferences map[string]json.RawMessage `json:"preferences"`
	}
	if json.Unmarshal(document, &envelope) != nil {
		return false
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
	var enabled bool
	return json.Unmarshal(preferences["traditional_chinese_output"], &enabled) == nil && enabled
}

var _ Session = (*tableSession)(nil)
