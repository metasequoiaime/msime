package importx

import "testing"

func TestImportCodeAndPercentageMatchRustRules(t *testing.T) {
	for _, tc := range []struct {
		kind        Kind
		format, raw string
		weight      int64
	}{
		{KindEnglish, "standard", "合成英文\tsynthetic-word\t7\n", 7},
		{KindEnglish, "standard", "合成英文\tdon't\t9\n", 9},
		{KindPinyin, "rime", "你好\tni hao\t0.015%\n", 2},
	} {
		report, err := Parse(tc.kind, tc.format, tc.raw, 1<<20)
		if err != nil || len(report.Entries) != 1 || report.Entries[0].Weight != tc.weight {
			t.Fatalf("case=%+v report=%+v err=%v", tc, report, err)
		}
	}
	for _, tc := range []struct {
		kind        Kind
		format, raw string
	}{
		{KindEnglish, "standard", "合成英文\tdon t\n"},
		{KindPinyin, "standard", "你好\tni hao\n"},
		{KindCantonese, "standard", "你好\tnei7 hou7\n"},
		{KindCantonese, "standard", "你好\t123\n"},
		{KindPinyin, "rime", "你好\tnihao\tNaN%\n"},
		{KindPinyin, "rime", "你好\tnihao\tInf%\n"},
		{KindPinyin, "rime", "你好\tnihao\t1e100%\n"},
	} {
		if report, err := Parse(tc.kind, tc.format, tc.raw, 1<<20); err != ErrNoUsableRows {
			t.Fatalf("case=%+v report=%+v err=%v", tc, report, err)
		}
	}
}
