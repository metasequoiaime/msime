// SPDX-License-Identifier: GPL-3.0-only

package quickphrase

import "testing"

func TestUsableTableFiltersAndSorts(t *testing.T) {
	got := UsableTable([]Entry{{Key: "b", Text: "乙"}, {Key: "A", Text: "大写"}, {Key: "a", Text: "甲"}, {Key: "c", Text: "\n"}, {Key: "d", Text: "😀"}})
	if len(got) != 3 || got[0].Key != "a" || got[1].Key != "b" || got[2].Key != "d" {
		t.Fatalf("table = %#v", got)
	}
}

func TestMergeDeduplicatesAndBounds(t *testing.T) {
	existing := []Candidate{{Text: "已有"}}
	table := []Entry{{Key: "a", Text: "已有"}, {Key: "ab", Text: "新增一"}, {Key: "ac", Text: "新增二"}}
	got := Merge("a", existing, table)
	if len(got) != 3 || got[1].Text != "新增一" || got[2].Text != "新增二" || got[1].Source != SourceQuickPhrase {
		t.Fatalf("merged = %#v", got)
	}
}
