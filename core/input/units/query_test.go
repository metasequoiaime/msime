// SPDX-License-Identifier: GPL-3.0-only

package units

import "testing"

func texts(rows []Result) []string {
	result := make([]string, len(rows))
	for index, row := range rows {
		result[index] = row.Text
	}
	return result
}

func TestQueryExplicitConversions(t *testing.T) {
	cases := map[string][]string{
		"3jin'g":   {"1500克", "1500", "3斤=1500克"},
		"3jintog":  {"1500克", "1500", "3斤=1500克"},
		"3jing":    {"1500克", "1500", "3斤=1500克"},
		"5kmmi":    {"3.10685596118667英里", "3.10685596118667", "5千米=3.10685596118667英里"},
		"1mile'km": {"1.609344千米", "1.609344", "1英里=1.609344千米"},
		"2liang'g": {"100克", "100", "2两=100克"},
		"1chi'cm":  {"33.3333333333333厘米", "33.3333333333333", "1尺=33.3333333333333厘米"},
		"1li'm":    {"500米", "500", "1里=500米"},
		"1kg'lb":   {"2.20462262184878磅", "2.20462262184878", "1千克=2.20462262184878磅"},
		"100cf":    {"212℉", "212", "100℃=212℉"},
		"32f'c":    {"0℃", "0", "32℉=0℃"},
		"0c'k":     {"273.15K", "273.15", "0℃=273.15K"},
		"-10cf":    {"14℉", "14", "-10℃=14℉"},
		"-40f'c":   {"-40℃", "-40", "-40℉=-40℃"},
		"+10cf":    {"50℉", "50", "+10℃=50℉"},
		"-0.5kg'g": {"-500克", "-500", "-0.5千克=-500克"},
		"+0.5kg'g": {"500克", "500", "+0.5千克=500克"},
		"-10c":     {"14℉", "263.15K"},
	}
	for code, want := range cases {
		if got := texts(Query(code)); join(got) != join(want) {
			t.Errorf("Query(%q) = %#v, want %#v", code, got, want)
		}
	}
}

func TestQueryImplicitTargetsAndValidation(t *testing.T) {
	if got := texts(Query("1mu")); join(got) != join([]string{"666.666666666667平方米", "0.0666666666666667公顷", "0.16473692097811英亩"}) {
		t.Fatalf("1mu = %#v", got)
	}
	if got := texts(Query("2jin")); len(got) != 3 || got[0] != "1000克" || got[1] != "1千克" || got[2] != "2.20462262184878磅" {
		t.Fatalf("2jin = %#v", got)
	}
	for _, code := range []string{"-cf", "+cf", "--1cf", "+-1cf", "-+1cf", "++1cf", "1-2cf", "1+2cf", "-.5cf", "+.5cf", "-1.cf", "+1.cf", "-1.2.3cf", "-1e2cf", "-1kg'm"} {
		if got := Query(code); len(got) != 0 {
			t.Errorf("Query(%q) = %#v, want empty", code, got)
		}
	}
	if got := Query("12345678901234567cf"); len(got) != 0 {
		t.Fatalf("long number = %#v", got)
	}
}

func join(values []string) string {
	result := ""
	for _, value := range values {
		result += "\x00" + value
	}
	return result
}
