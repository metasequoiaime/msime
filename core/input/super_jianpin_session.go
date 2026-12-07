// SPDX-License-Identifier: GPL-3.0-only

package input

import msimeengine "msime/engine-go"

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

var _ Session = (*superJianpinSession)(nil)
