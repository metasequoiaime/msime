// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"strings"

	"msime/core/input/unicodequery"
	msimeengine "msime/engine-go"
)

// unicodeSession 由 Go 生成 U 模式的当前码位候选，状态和提交仍由底层会话维护。
type unicodeSession struct{ Session }

// NewUnicodeSession 在已有会话外接入 Unicode 查询 owner。
func NewUnicodeSession(session Session) Session { return &unicodeSession{Session: session} }

func (s *unicodeSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeUnicode || row != 0 {
		return s.Session.Candidate(generation, row)
	}
	if generation != view.Generation {
		return s.Session.Candidate(generation, row)
	}
	result, ok := unicodequery.Query(strings.TrimPrefix(view.EditingText, "U"))
	if !ok {
		return s.Session.Candidate(generation, row)
	}
	return msimeengine.InputCandidate{
		Generation: generation,
		Row:        0,
		Seat:       0,
		Source:     msimeengine.SourceGenerated,
		Text:       result.Text,
		Code:       result.Pinyin,
	}, nil
}

var _ Session = (*unicodeSession)(nil)
