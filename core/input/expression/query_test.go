// SPDX-License-Identifier: GPL-3.0-only

package expression

import "testing"

func texts(rows []Result) []string {
	result := make([]string, len(rows))
	for index, row := range rows {
		result[index] = row.Text
	}
	return result
}

func TestQueryArithmetic(t *testing.T) {
	for code, want := range map[string][]string{
		"1+2":     {"3", "1+2=3", "叁元整"},
		"0.1+0.2": {"0.3", "0.1+0.2=0.3", "叁角"},
		"2*(3+4)": {"14", "2*(3+4)=14", "壹拾肆元整"},
		"2^10":    {"1024", "2^10=1024", "壹仟零贰拾肆元整"},
		"7%3":     {"1", "7%3=1", "壹元整"},
		"1/3":     {"0.333333333333333", "1/3=0.333333333333333"},
		"10-12":   {"-2", "10-12=-2"},
		"-(1-1)":  {"0", "-(1-1)=0", "零元整"},
		"10^20":   {"1e20", "10^20=1e20"},
	} {
		if got := texts(Query(code)); len(got) != len(want) || stringsJoin(got) != stringsJoin(want) {
			t.Errorf("Query(%q) = %#v, want %#v", code, got, want)
		}
	}
}

func TestQueryNumbersAndInvalidExpressions(t *testing.T) {
	for code, want := range map[string][]string{
		"123":     {"一百二十三", "壹佰贰拾叁", "壹佰贰拾叁元整"},
		"10":      {"十", "壹拾", "壹拾元整"},
		"14":      {"十四", "壹拾肆", "壹拾肆元整"},
		"100200":  {"十万零二百", "壹拾万零贰佰", "壹拾万零贰佰元整"},
		"0":       {"零", "零", "零元整"},
		"123.45":  {"一百二十三点四五", "壹佰贰拾叁元肆角伍分"},
		"10.05":   {"十点零五", "壹拾元零伍分"},
		"0.5":     {"零点五", "伍角"},
		"12.00":   {"十二点零零", "壹拾贰元整"},
		"3.14159": {"三点一四一五九"},
	} {
		if got := texts(Query(code)); stringsJoin(got) != stringsJoin(want) {
			t.Errorf("Query(%q) = %#v, want %#v", code, got, want)
		}
	}
	for _, code := range []string{"", "1+", "(1+2", "1/0", "0/0", "*3", "1..2", "2^99999", "1+a", "１+2", "1."} {
		if got := Query(code); len(got) != 0 {
			t.Errorf("Query(%q) = %#v, want empty", code, got)
		}
	}
}

func TestQueryDisputedPowers(t *testing.T) {
	for _, code := range []string{"2^3^2", "-2^2", "3*-2^2", "-(1+1)^2", "2^-3^2"} {
		if got := Query(code); len(got) != 0 {
			t.Errorf("Query(%q) = %#v, want empty", code, got)
		}
	}
	for code, want := range map[string]string{"2^(3^2)": "512", "(2^3)^2": "64", "(-2)^2": "4", "-(2^2)": "-4", "2^-2": "0.25", "-2*3": "-6"} {
		rows := Query(code)
		if len(rows) == 0 || rows[0].Text != want {
			t.Errorf("Query(%q) = %#v, want first %q", code, rows, want)
		}
	}
}

func TestQueryLargeAndRoundedNumbers(t *testing.T) {
	for code, want := range map[string]string{
		"1000000000000":    "一万亿",
		"1234567890123+1":  "1234567890124",
		"98765432101.55+1": "98765432102.55",
		"1e":               "",
	} {
		rows := Query(code)
		if want == "" {
			if len(rows) != 0 {
				t.Errorf("Query(%q) = %#v, want empty", code, rows)
			}
			continue
		}
		if len(rows) == 0 || rows[0].Text != want {
			t.Errorf("Query(%q) = %#v, want first %q", code, rows, want)
		}
	}
}

func stringsJoin(values []string) string {
	result := ""
	for _, value := range values {
		result += "\x00" + value
	}
	return result
}
