package importx

import "testing"

func TestParseStandardAndWindowsRows(t *testing.T) {
	report, err := Parse(KindPinyin, "standard", "你好\tni'hao\t7\n世界\tshi'jie\n", 1<<20)
	if err != nil || len(report.Entries) != 2 || report.Entries[0].Weight != 7 || report.Entries[1].Weight != DefaultWeight {
		t.Fatalf("report=%+v err=%v", report, err)
	}
	windows, err := Parse(KindWubi, "windows", "wq\t你好\t9\n", 1<<20)
	if err != nil || len(windows.Entries) != 1 || windows.Entries[0].Key != "wq" {
		t.Fatalf("windows=%+v err=%v", windows, err)
	}
}

func TestParseGboardAndFailureLines(t *testing.T) {
	report, err := Parse(KindPinyin, "standard", "# Gboard Dictionary Version:1\nhecheng\t合成\tzh-CN\n坏行\n\t测试\tzh-CN\n", 1<<20)
	if err != nil || len(report.Entries) != 1 || report.Failed != 2 || report.FirstFailures[0].Line != 3 || report.FirstFailures[1].Issue != IssueEmptyKey {
		t.Fatalf("report=%+v err=%v", report, err)
	}
}

func TestParseRimeAndControlBoundary(t *testing.T) {
	report, err := Parse(KindPinyin, "rime", "---\nname: test\n...\n你好\tnǐ hǎo\n", 1<<20)
	if err != nil || len(report.Entries) != 1 || report.Entries[0].Key != "ni hao" {
		t.Fatalf("report=%+v err=%v", report, err)
	}
	if _, err := Parse(KindPinyin, "standard", "你好\tni'hao\a", 1<<20); err != ErrControlCharacters {
		t.Fatalf("control error=%v", err)
	}
}

func TestParseTruncatesAfterMaxEntries(t *testing.T) {
	text := ""
	for i := 0; i < MaxEntries+1; i++ {
		text += "你好\tni'hao\n"
	}
	report, err := Parse(KindPinyin, "standard", text, 1<<20)
	if err != nil || len(report.Entries) != MaxEntries || !report.Truncated {
		t.Fatalf("report=%+v err=%v", report, err)
	}
}
