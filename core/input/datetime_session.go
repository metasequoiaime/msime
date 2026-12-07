// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"sync"
	"time"

	"msime/core/input/datetime"
	msimeengine "msime/engine-go"
)

// datetimeSession 接管 T 模式的无状态候选查询，输入状态和提交仍由底层会话维护。
type datetimeSession struct {
	Session
	mu         sync.Mutex
	cacheReady bool
	cacheGen   uint64
	cacheCode  string
	cache      []datetime.Result
}

// NewDateTimeSession 在已有会话外接入 T 模式的 Go 查询 owner。
func NewDateTimeSession(session Session) Session { return &datetimeSession{Session: session} }

func (s *datetimeSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeDateTime || generation != view.Generation {
		return s.Session.Candidate(generation, row)
	}
	if row >= uint32(view.CandidateCount) {
		return s.Session.Candidate(generation, row)
	}
	code := view.EditingText
	if len(code) == 0 || code[0] != 'T' {
		return s.Session.Candidate(generation, row)
	}
	results, ok := s.results(generation, code)
	if !ok {
		return s.Session.Candidate(generation, row)
	}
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
	}, nil
}

func (s *datetimeSession) CandidatesJSON(start, count uint32) (json.RawMessage, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeDateTime {
		return s.Session.CandidatesJSON(start, count)
	}
	code := view.EditingText
	if len(code) == 0 || code[0] != 'T' {
		return s.Session.CandidatesJSON(start, count)
	}
	results, ok := s.results(view.Generation, code)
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

func (s *datetimeSession) results(generation uint64, code string) ([]datetime.Result, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.cacheReady || s.cacheGen != generation || s.cacheCode != code {
		now := time.Now()
		results, ok := datetime.Query(code[1:], datetime.LocalDateTime{
			Year:    uint32(now.Year()),
			Month:   uint32(now.Month()),
			Day:     uint32(now.Day()),
			Weekday: uint32(now.Weekday()),
			Hour:    uint32(now.Hour()),
			Minute:  uint32(now.Minute()),
			Second:  uint32(now.Second()),
		}, datetime.ResultLimit)
		if !ok {
			return nil, false
		}
		s.cacheReady = true
		s.cacheGen = generation
		s.cacheCode = code
		s.cache = append(s.cache[:0], results...)
	}
	return append([]datetime.Result(nil), s.cache...), true
}

var _ Session = (*datetimeSession)(nil)
