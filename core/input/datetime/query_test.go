// SPDX-License-Identifier: GPL-3.0-only

package datetime

import "testing"

func sample() LocalDateTime {
	return LocalDateTime{Year: 2026, Month: 9, Day: 9, Weekday: 3, Hour: 8, Minute: 5, Second: 0}
}

func TestQueryDateAliases(t *testing.T) {
	rows, ok := Query("rq", sample(), 3)
	if !ok || len(rows) != 3 {
		t.Fatalf("rows = %#v, ok=%v", rows, ok)
	}
	want := []string{"2026年9月9日", "2026-09-09", "2026/09/09"}
	for index, row := range rows {
		if row.Text != want[index] || row.Weight != 3-index || row.Source != SourceGenerated {
			t.Fatalf("row[%d] = %#v", index, row)
		}
	}
}

func TestQueryLunarAliases(t *testing.T) {
	now := LocalDateTime{Year: 2026, Month: 8, Day: 9, Weekday: 0, Hour: 8, Minute: 5, Second: 0}
	for _, keyword := range []string{"nl", "nongli", "yinli"} {
		rows, ok := Query(keyword, now, 2)
		if !ok || len(rows) != 2 || rows[0].Text != "丙午年六月二十七日" || rows[1].Text != "丙午年六月二十七日 星期日" {
			t.Fatalf("%s rows = %#v, ok=%v", keyword, rows, ok)
		}
	}
	rows, ok := Query("nongli", LocalDateTime{Year: 2023, Month: 3, Day: 22, Weekday: 3, Hour: 9, Minute: 5, Second: 7}, 1)
	if !ok || len(rows) != 1 || rows[0].Text != "癸卯年闰二月一日" {
		t.Fatalf("leap rows = %#v, ok=%v", rows, ok)
	}
	rows, ok = Query("rq", LocalDateTime{Year: 2200, Month: 6, Day: 15, Weekday: 0, Hour: 9, Minute: 5, Second: 7}, ResultLimit)
	if !ok || len(rows) != 19 || rows[15].Text != "贰贰零零年陆月壹伍日" {
		t.Fatalf("out-of-calendar rows = %#v, ok=%v", rows, ok)
	}
	rows, ok = Query("nongli", LocalDateTime{Year: 2033, Month: 12, Day: 22, Weekday: 4, Hour: 9, Minute: 5, Second: 7}, 1)
	if !ok || len(rows) != 1 || rows[0].Text != "癸丑年闰十一月一日" {
		t.Fatalf("late leap rows = %#v, ok=%v", rows, ok)
	}
}

func TestQueryRejectsInvalidDateAndKeyword(t *testing.T) {
	invalid := sample()
	invalid.Day = 31
	if invalid.Valid() {
		t.Fatal("invalid date accepted by Valid")
	}
	if _, ok := Query("unknown", sample(), 3); ok {
		t.Fatal("unknown keyword accepted")
	}
}

func TestQueryDateTimeAliases(t *testing.T) {
	now := LocalDateTime{Year: 2026, Month: 8, Day: 9, Weekday: 0, Hour: 14, Minute: 30, Second: 0}
	rows, ok := Query("sj", now, ResultLimit)
	if !ok || len(rows) != 13 || rows[0].Text != "14:30" || rows[6].Text != "下午两点半" {
		t.Fatalf("time rows = %#v, ok=%v", rows, ok)
	}
	rows, ok = Query("shengxiao", now, 1)
	if !ok || rows[0].Text != "马年" {
		t.Fatalf("zodiac rows = %#v, ok=%v", rows, ok)
	}
}

func TestQueryCalendarSummary(t *testing.T) {
	now := LocalDateTime{Year: 2026, Month: 10, Day: 26, Weekday: 1, Hour: 9, Minute: 5, Second: 7}
	wants := map[string]string{
		"jidu": "2026年第4季度", "tianshu": "已过298天/剩67天", "daojishi": "已过298天/剩67天",
		"zhou": "已过43周/剩10周", "shengxiao": "马年", "shu": "马年",
	}
	for keyword, want := range wants {
		rows, ok := Query(keyword, now, ResultLimit)
		if !ok || len(rows) != 1 || rows[0].Text != want {
			t.Fatalf("%s rows = %#v, ok=%v", keyword, rows, ok)
		}
	}
	rows, ok := Query("zhou", LocalDateTime{Year: 2027, Month: 1, Day: 1, Weekday: 5, Hour: 9, Minute: 5, Second: 7}, ResultLimit)
	if !ok || len(rows) != 1 || rows[0].Text != "已过52周/剩1周" {
		t.Fatalf("new year rows = %#v, ok=%v", rows, ok)
	}
}

func TestQueryClampsWeekdayForLocalClock(t *testing.T) {
	now := sample()
	now.Weekday = 9
	rows, ok := Query("week", now, ResultLimit)
	if !ok || len(rows) != 3 || rows[0].Text != "星期六" || rows[1].Text != "Saturday" || rows[2].Text != "Sat" {
		t.Fatalf("weekday rows = %#v, ok=%v", rows, ok)
	}
}
