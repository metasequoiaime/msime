// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"

	"msime/core/input/quickphrase"
)

// NewQuickPhraseSession 在输入会话外接入快捷短语表 owner。
func NewQuickPhraseSession(session Session) Session { return &quickPhraseSession{Session: session} }

type quickPhraseSession struct{ Session }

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
