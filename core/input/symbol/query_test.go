// SPDX-License-Identifier: GPL-3.0-only

package symbol

import "testing"

func texts(rows []Result) []string {
	result := make([]string, len(rows))
	for index, row := range rows {
		result[index] = row.Text
	}
	return result
}

func has(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func TestQueryGroupCodesAndNames(t *testing.T) {
	for code, want := range map[string]string{"xl": "α", "sx": "∑", "jt": "→", "szq": "①", "alpha": "α", "infinity": "∞", "sum": "∑", "rightarrow": "→"} {
		values := texts(Query(code))
		if !has(values, want) {
			t.Errorf("Query(%q) = %#v, want %q", code, values, want)
		}
	}
	if got := texts(Query("Rightarrow")); len(got) != 2 || got[0] != "→" || got[1] != "⇒" {
		t.Fatalf("Rightarrow = %#v", got)
	}
}

func TestQueryPrefixesAndDeduplication(t *testing.T) {
	values := texts(Query("x"))
	if !has(values, "α") || !has(values, "Α") {
		t.Fatalf("x = %#v", values)
	}
	for index, value := range values {
		for _, later := range values[index+1:] {
			if value == later {
				t.Fatalf("duplicate %q in %#v", value, values)
			}
		}
	}
	if len(Query("x'1")) != 0 || len(Query("")) != 0 {
		t.Fatal("invalid symbol code accepted")
	}
}

func TestQueryRowsAreGenerated(t *testing.T) {
	rows := Query("xl")
	if len(rows) == 0 || len(rows) > ResultLimit {
		t.Fatalf("rows = %#v", rows)
	}
	for _, row := range rows {
		if row.Source != SourceEmoji || row.Weight != 0 {
			t.Fatalf("row metadata = %#v", row)
		}
	}
}
