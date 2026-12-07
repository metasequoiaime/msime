// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"

	"msime/core/input/chaizi"
	"msime/core/input/symbol"
	msimeengine "msime/engine-go"
)

// tableSession 接管 C/S 模式的固定表候选查询，输入状态和提交仍由底层会话维护。
type tableSession struct {
	Session
	traditionalOutput bool
}

// NewTableSession 在已有会话外接入 C/S 模式的 Go 查询 owner。
func NewTableSession(session Session, hostJSON []byte) Session {
	return &tableSession{Session: session, traditionalOutput: readTraditionalOutput(hostJSON)}
}

func (s *tableSession) Reload(document []byte) error {
	if err := s.Session.Reload(document); err != nil {
		return err
	}
	if document != nil {
		s.traditionalOutput = readTraditionalOutput(document)
	}
	return nil
}

func (s *tableSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || generation != view.Generation || row >= uint32(view.CandidateCount) {
		return s.Session.Candidate(generation, row)
	}
	code := view.EditingText
	if len(code) < 2 {
		return s.Session.Candidate(generation, row)
	}
	var text string
	var codeValue string
	var source msimeengine.Source
	switch {
	case view.LocalMode == msimeengine.LocalModeChaizi && (view.Scheme == msimeengine.SchemeQuanpin || view.Scheme == msimeengine.SchemeWubi):
		results := chaizi.Query(code[1:], s.traditionalOutput)
		if int(row) >= len(results) {
			return s.Session.Candidate(generation, row)
		}
		text = results[row].Text
		codeValue = results[row].Pinyin
		source = msimeengine.Source(results[row].Source)
	case view.LocalMode == msimeengine.LocalModeSymbol:
		results := symbol.Query(code[1:])
		if int(row) >= len(results) {
			return s.Session.Candidate(generation, row)
		}
		text = results[row].Text
		source = msimeengine.Source(results[row].Source)
	default:
		return s.Session.Candidate(generation, row)
	}
	return msimeengine.InputCandidate{
		Generation: generation,
		Row:        row,
		Seat:       row,
		Source:     source,
		Text:       text,
		Code:       codeValue,
	}, nil
}

func readTraditionalOutput(document []byte) bool {
	var envelope struct {
		Preferences map[string]json.RawMessage `json:"preferences"`
	}
	if json.Unmarshal(document, &envelope) != nil {
		return false
	}
	preferences := envelope.Preferences
	if raw, ok := preferences["doc"]; ok {
		var nested struct {
			Preferences map[string]json.RawMessage `json:"preferences"`
		}
		if json.Unmarshal(raw, &nested) == nil && nested.Preferences != nil {
			preferences = nested.Preferences
		}
	}
	var enabled bool
	return json.Unmarshal(preferences["traditional_chinese_output"], &enabled) == nil && enabled
}

var _ Session = (*tableSession)(nil)
