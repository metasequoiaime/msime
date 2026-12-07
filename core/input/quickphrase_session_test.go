// SPDX-License-Identifier: GPL-3.0-only

package input

import (
	"encoding/json"
	"testing"
)

func TestPrepareQuickPhraseTablesFiltersAndSortsEntries(t *testing.T) {
	prepared := PrepareQuickPhraseTables([]byte(`{"quick_phrase_table":[{"key":"b","text":"乙"},{"key":"A","text":"无效"},{"key":"a","text":"甲"},{"key":"c","text":"\n"}],"command_table":[]}`))
	var document struct {
		Quick []struct {
			Key  string `json:"key"`
			Text string `json:"text"`
		} `json:"quick_phrase_table"`
	}
	if err := json.Unmarshal(prepared, &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Quick) != 2 || document.Quick[0].Key != "a" || document.Quick[1].Key != "b" {
		t.Fatalf("prepared = %s", prepared)
	}
}

func TestPrepareQuickPhraseTablesPreservesUnknownShapeForEngine(t *testing.T) {
	original := []byte(`{"quick_phrase_table":[{"key":"a","text":"甲","extra":true}]}`)
	prepared := PrepareQuickPhraseTables(original)
	if string(prepared) != string(original) {
		t.Fatalf("prepared = %s, want original %s", prepared, original)
	}
}
