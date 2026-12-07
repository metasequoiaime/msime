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
	traditionalOutput bool
}

type tableCandidate struct {
	text   string
	code   string
	source msimeengine.Source
}

// NewTableSession 在已有会话外接入 C/S 模式的 Go 查询 owner。
func NewTableSession(session Session, hostJSON []byte) Session {
	return &tableSession{Session: session, traditionalOutput: readTraditionalOutput(hostJSON)}
}

func (s *tableSession) Reload(document []byte) error {
	if err := s.Session.Reload(document); err != nil {
		return err
	}
	if document != nil {
		s.traditionalOutput = readTraditionalOutput(document)
	}
	return nil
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
