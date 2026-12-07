// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"sync"
	"time"

	"msime/core/input/command"
	"msime/core/input/datetime"
	msimeengine "msime/engine-go"
)

// commandSession 接管 `/` 模式中 Go 能独立生成的内置候选，用户命令表和插件行仍由底层会话维护。
type commandSession struct {
	Session
	mu         sync.Mutex
	table      []command.CommandTableEntry
	cacheReady bool
	cacheGen   uint64
	cacheCode  string
	cache      []command.Result
}

// NewCommandSession 在已有会话外接入 `/` 模式的 Go 查询 owner。
func NewCommandSession(session Session, tablesJSON []byte) Session {
	owner := &commandSession{Session: session}
	owner.table = readCommandTable(tablesJSON)
	return owner
}

func (s *commandSession) SetTables(document []byte) error {
	if err := s.Session.SetTables(document); err != nil {
		return err
	}
	s.mu.Lock()
	s.table = readCommandTable(document)
	s.cacheReady = false
	s.mu.Unlock()
	return nil
}

func (s *commandSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeCommand || generation != view.Generation || row >= uint32(view.CandidateCount) {
		return s.Session.Candidate(generation, row)
	}
	code := view.EditingText
	if len(code) < 2 || code[0] != '/' {
		return s.Session.Candidate(generation, row)
	}
	results, ok := s.results(generation, code)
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
	}, nil
}

func (s *commandSession) CandidatesJSON(start, count uint32) (json.RawMessage, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeCommand {
		return s.Session.CandidatesJSON(start, count)
	}
	code := view.EditingText
	if len(code) < 2 || code[0] != '/' {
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
		candidate := sessionCandidateSnapshotRow{Text: result.Text, Code: result.Code, Source: uint8(result.Source), Highlighted: start+uint32(index) == view.Highlighted}
		candidate.ID.Index = uint64(start) + uint64(index)
		rows = append(rows, candidate)
	}
	return json.Marshal(sessionCandidateSnapshot{Generation: view.Generation, Candidates: rows})
}

func (s *commandSession) results(generation uint64, code string) ([]command.Result, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.cacheReady || s.cacheGen != generation || s.cacheCode != code {
		now := time.Now()
		s.cache = command.Query(code[1:], datetime.LocalDateTime{
			Year:    uint32(now.Year()),
			Month:   uint32(now.Month()),
			Day:     uint32(now.Day()),
			Weekday: uint32(now.Weekday()),
			Hour:    uint32(now.Hour()),
			Minute:  uint32(now.Minute()),
			Second:  uint32(now.Second()),
		}, s.table)
		s.cacheReady = true
		s.cacheGen = generation
		s.cacheCode = code
	}
	return append([]command.Result(nil), s.cache...), true
}

func readCommandTable(document []byte) []command.CommandTableEntry {
	var envelope struct {
		CommandTable []command.CommandTableEntry `json:"command_table"`
	}
	if json.Unmarshal(document, &envelope) != nil {
		return nil
	}
	return append([]command.CommandTableEntry(nil), envelope.CommandTable...)
}

var _ Session = (*commandSession)(nil)
