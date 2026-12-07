// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"

	msimeengine "msime/engine-go"
)

// NewSuperJianpinSession 在超级简拼模式的候选读取边界接入 Go。超级简拼状态、候选排序和提交仍由 Engine 负责。
func NewSuperJianpinSession(session Session) Session { return &superJianpinSession{Session: session} }

type superJianpinSession struct{ Session }

func (s *superJianpinSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || generation != view.Generation || row >= view.CandidateCount || view.LocalMode != msimeengine.LocalModeSuperJianpin {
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

func (s *superJianpinSession) CandidatesJSON(start, count uint32) (json.RawMessage, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeSuperJianpin {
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

var _ Session = (*superJianpinSession)(nil)
