// SPDX-License-Identifier: GPL-3.0-only

package input

import msimeengine "msime/engine-go"

// NewJapaneseSession 在临时日文模式的候选读取边界接入 Go。日文模型查询和候选排序仍由 Engine 负责。
func NewJapaneseSession(session Session) Session { return &japaneseSession{Session: session} }

type japaneseSession struct{ Session }

func (s *japaneseSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || generation != view.Generation || row >= view.CandidateCount || view.LocalMode != msimeengine.LocalModeTemporaryJapanese {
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

var _ Session = (*japaneseSession)(nil)
