// SPDX-License-Identifier: GPL-3.0-only

package chaizi

import "testing"

func words(rows []Result) []string {
	result := make([]string, len(rows))
	for index, row := range rows {
		result[index] = row.Text
	}
	return result
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func TestQuerySamples(t *testing.T) {
	for code, want := range map[string]string{"huohuohuo": "焱", "nvzi": "好", "muzi": "李", "shouchi": "拆"} {
		got := words(Query(code, false))
		if len(got) == 0 || got[0] != want {
			t.Fatalf("Query(%q) = %#v, want first %q", code, got, want)
		}
	}
}

func TestQuerySeparatorsAndPrefixCompletion(t *testing.T) {
	if words(Query("huo'huo'huo", false))[0] != words(Query("huohuohuo", false))[0] {
		t.Fatal("valid separators changed result")
	}
	if len(Query("hu'ohuohuo", false)) != 0 || len(Query("n'vzi", false)) != 0 {
		t.Fatal("invalid separators accepted")
	}
	if len(Query("hen", false)) != 0 || !contains(words(Query("huohuo", false)), "焱") {
		t.Fatal("prefix completion boundary changed")
	}
}

func TestQueryTraditionalOutputAndMetadata(t *testing.T) {
	plain := Query("yanyi", false)
	traditional := Query("yanyi", true)
	if !contains(words(plain), "議") || !contains(words(traditional), "议") || contains(words(traditional), "議") {
		t.Fatalf("traditional rows plain=%#v traditional=%#v", words(plain), words(traditional))
	}
	if len(plain) == 0 || plain[0].Source != SourceGenerated || plain[0].Pinyin != "yan'yi" || plain[0].Weight != len(plain) {
		t.Fatalf("metadata = %#v", plain)
	}
}

func TestQueryRejectsUppercaseAndEmpty(t *testing.T) {
	for _, code := range []string{"", "xyzzy", "PU", "hUohuohuo", "'"} {
		if got := Query(code, false); len(got) != 0 {
			t.Errorf("Query(%q) = %#v, want empty", code, got)
		}
	}
}
