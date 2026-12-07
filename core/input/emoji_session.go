// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"math"

	msimeengine "msime/engine-go"
)

// NewEmojiSession 在 E/M 模式的候选读取边界接入 Go。资源查询和组字仍由底层 Engine 负责，Go 只把候选快照投影为输入会话候选。
func NewEmojiSession(session Session) Session { return &emojiSession{Session: session} }

type emojiSession struct{ Session }

type emojiCandidateSnapshot struct {
	Generation uint64                `json:"generation"`
	Candidates []emojiCandidateEntry `json:"candidates"`
}

type emojiCandidateEntry struct {
	ID struct {
		Index uint64 `json:"index"`
	} `json:"id"`
	Text                string `json:"text"`
	Code                string `json:"code"`
	Annotation          string `json:"annotation"`
	Source              uint8  `json:"source"`
	Corrected           bool   `json:"corrected"`
	ConfidentCorrection bool   `json:"confident_correction"`
	FixedPosition       uint32 `json:"fixed_position"`
	Highlighted         bool   `json:"highlighted"`
	TranslationReserved bool   `json:"translation_reserved"`
	Translation         string `json:"translation"`
	ScriptAnnotation    string `json:"script_annotation"`
}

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
	var snapshot emojiCandidateSnapshot
	if json.Unmarshal(raw, &snapshot) != nil || snapshot.Generation != generation || int(row) >= len(snapshot.Candidates) {
		return s.Session.Candidate(generation, row)
	}
	entry := snapshot.Candidates[row]
	if entry.ID.Index > math.MaxUint32 {
		return s.Session.Candidate(generation, row)
	}
	var flags msimeengine.InputCandidateFlags
	if entry.Highlighted {
		flags |= msimeengine.InputCandidateHighlighted
	}
	if entry.Corrected {
		flags |= msimeengine.InputCandidateCorrected
	}
	if entry.ConfidentCorrection {
		flags |= msimeengine.InputCandidateConfidentCorrection
	}
	if entry.TranslationReserved {
		flags |= msimeengine.InputCandidateTranslationReserved
	}
	return msimeengine.InputCandidate{
		Flags:            flags,
		Generation:       generation,
		Row:              row,
		Seat:             uint32(entry.ID.Index),
		Source:           msimeengine.Source(entry.Source),
		FixedPosition:    entry.FixedPosition,
		Text:             entry.Text,
		Code:             entry.Code,
		Annotation:       entry.Annotation,
		Translation:      entry.Translation,
		ScriptAnnotation: entry.ScriptAnnotation,
	}, nil
}

var _ Session = (*emojiSession)(nil)
