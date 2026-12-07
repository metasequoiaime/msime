// SPDX-License-Identifier: GPL-3.0-only

package input

import msimeengine "msime/engine-go"

// NewNormalCandidateSession 在普通组字模式的候选读取边界接入 Go。Engine 继续拥有词库、云候选、排序、学习和提交。
func NewNormalCandidateSession(session Session) Session {
	return &normalCandidateSession{Session: session}
}

type normalCandidateSession struct{ Session }

func (s *normalCandidateSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || generation != view.Generation || row >= view.CandidateCount || view.LocalMode != msimeengine.LocalModeNone {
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

var _ Session = (*normalCandidateSession)(nil)
