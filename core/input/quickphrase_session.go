// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"

	"msime/core/input/quickphrase"
	msimeengine "msime/engine-go"
)

// NewQuickPhraseSession 在输入会话外接入快捷短语表 owner。
func NewQuickPhraseSession(session Session) Session { return &quickPhraseSession{Session: session} }

type quickPhraseSession struct{ Session }

func (s *quickPhraseSession) Candidate(generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	view, err := s.Session.View()
	if err != nil || generation != view.Generation || row >= view.CandidateCount || view.LocalMode != msimeengine.LocalModeQuickPhrase {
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

func (s *quickPhraseSession) CandidatesJSON(start, count uint32) (json.RawMessage, error) {
	view, err := s.Session.View()
	if err != nil || view.LocalMode != msimeengine.LocalModeQuickPhrase {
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

func (s *quickPhraseSession) SetTables(document []byte) error {
	return s.Session.SetTables(PrepareQuickPhraseTables(document))
}

// PrepareQuickPhraseTables 在进入 Engine 前校验、过滤并排序宿主快捷短语表。文档形状无法安全识别时原样交给底层校验。
func PrepareQuickPhraseTables(document []byte) []byte {
	var envelope map[string]json.RawMessage
	if json.Unmarshal(document, &envelope) != nil {
		return document
	}
	raw, ok := envelope["quick_phrase_table"]
	if !ok {
		return document
	}
	var objects []map[string]json.RawMessage
	if json.Unmarshal(raw, &objects) != nil {
		return document
	}
	entries := make([]quickphrase.Entry, len(objects))
	for index, object := range objects {
		if _, ok := object["key"]; !ok {
			return document
		}
		if _, ok := object["text"]; !ok {
			return document
		}
		for key := range object {
			if key != "key" && key != "text" {
				return document
			}
		}
		encoded, err := json.Marshal(object)
		if err != nil || json.Unmarshal(encoded, &entries[index]) != nil {
			return document
		}
	}
	encoded, err := json.Marshal(quickphrase.UsableTable(entries))
	if err != nil {
		return document
	}
	envelope["quick_phrase_table"] = encoded
	prepared, err := json.Marshal(envelope)
	if err != nil {
		return document
	}
	return prepared
}

var _ Session = (*quickPhraseSession)(nil)
