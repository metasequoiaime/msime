// SPDX-License-Identifier: GPL-3.0-only

package input

import msimeengine "msime/engine-go"

// NewEmojiSession 在 E/M 模式的候选读取边界接入 Go。资源查询和组字仍由底层 Engine 负责，Go 只把候选快照投影为输入会话候选。
func NewEmojiSession(session Session) Session { return &emojiSession{Session: session} }

type emojiSession struct{ Session }

func (s *emojiSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || generation != view.Generation || row >= view.CandidateCount ||
		(view.LocalMode != msimeengine.LocalModeEmoji && view.LocalMode != msimeengine.LocalModeKaomoji) {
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

var _ Session = (*emojiSession)(nil)
