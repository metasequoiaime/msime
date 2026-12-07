// SPDX-License-Identifier: GPL-3.0-only

package input

import (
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
	results := make([]expressionCandidate, 0)
	for _, result := range units.Query(code[1:]) {
		results = append(results, expressionCandidate{text: result.Text, source: msimeengine.Source(result.Source)})
	}
	if len(results) == 0 {
		for _, result := range expression.Query(code[1:]) {
			results = append(results, expressionCandidate{text: result.Text, source: msimeengine.Source(result.Source)})
		}
	}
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

var _ Session = (*expressionSession)(nil)
