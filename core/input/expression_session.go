// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"

	"msime/core/input/expression"
	"msime/core/input/units"
	msimeengine "msime/engine-go"
)

// expressionSession 接管 V 模式的无状态候选查询，输入状态和提交仍由底层会话维护。
type expressionSession struct{ Session }

type expressionCandidate struct {
	text   string
	source msimeengine.Source
}

// NewExpressionSession 在已有会话外接入 V 模式的 Go 查询 owner。
func NewExpressionSession(session Session) Session { return &expressionSession{Session: session} }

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
