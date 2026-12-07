// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
)

// NewCandidateViewSession 统一把完整视图里的候选数组接到 Go 的候选快照边界。
// 引擎仍负责组字、词库、排序、学习和提交，Go 只替换已经由 CandidatesJSON 投影的读取结果。
func NewCandidateViewSession(session Session) Session {
	return &candidateViewSession{Session: session}
}

type candidateViewSession struct{ Session }

func (s *candidateViewSession) ViewJSON() (json.RawMessage, error) {
	raw, err := s.Session.ViewJSON()
	if err != nil {
		return raw, err
	}
	view, err := s.Session.View()
	if err != nil {
		return raw, nil
	}
	candidatesRaw, err := s.Session.CandidatesJSON(0, 0)
	if err != nil {
		return raw, nil
	}
	var snapshot sessionCandidateSnapshot
	if json.Unmarshal(candidatesRaw, &snapshot) != nil || snapshot.Generation != view.Generation || len(snapshot.Candidates) != int(view.CandidateCount) {
		return raw, nil
	}
	var document map[string]json.RawMessage
	if json.Unmarshal(raw, &document) != nil {
		return raw, nil
	}
	encodedCandidates, err := json.Marshal(snapshot.Candidates)
	if err != nil {
		return raw, nil
	}
	document["candidates"] = encodedCandidates
	encoded, err := json.Marshal(document)
	if err != nil {
		return raw, nil
	}
	return encoded, nil
}

var _ Session = (*candidateViewSession)(nil)
