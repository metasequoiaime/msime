package typingstats_test

import (
	"math"
	"testing"
	"time"

	"msime/settings-nsgo/internal/pages/typingstats"
	"msime/settings-nsgo/internal/pages/typingstats/locales"
)

func TestActiveTimeIsWrittenInChinese(t *testing.T) {
	for ms, want := range map[int64]string{0: "0分", -5: "0分", 400: "1秒", 30_000: "30秒", 5 * 60_000: "5分", 120 * 60_000: "2小时", 90 * 60_000: "1小时30分"} {
		if got := typingstats.FormatActiveTime(ms); got != want {
			t.Errorf("FormatActiveTime(%d) = %q, want %q", ms, got, want)
		}
	}
}

func TestStreaksCountConsecutiveDays(t *testing.T) {
	days := []string{"2025-12-28", "2025-12-29", "2025-12-30", "2026-01-02", "2026-01-03"}
	if got := typingstats.CurrentStreak(days, "2026-01-03"); got != 2 {
		t.Errorf("streak through today %d", got)
	}
	if got := typingstats.CurrentStreak(days, "2026-01-04"); got != 2 {
		t.Errorf("streak through yesterday %d", got)
	}
	if got := typingstats.CurrentStreak(days, "2026-01-05"); got != 0 {
		t.Errorf("broken streak %d", got)
	}
	if got := typingstats.LongestStreak(days); got != 3 {
		t.Errorf("longest %d", got)
	}
	if typingstats.AddDays("2024-02-28", 1) != "2024-02-29" || typingstats.AddDays("bad", 1) != "bad" {
		t.Error("AddDays does not follow the calendar")
	}
}

func TestThePhoneTrendCoversTheRecordedSpan(t *testing.T) {
	today := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		days map[string]int64
		want int
	}{
		{nil, 30},
		{map[string]int64{"2025-12-20": 1}, 30},
		{map[string]int64{"2025-10-01": 1, "junk": 3}, 93},
		{map[string]int64{"2023-01-01": 1}, 366},
	}
	for _, c := range cases {
		if got := typingstats.MobileTrendLength(c.days, today); got != c.want {
			t.Errorf("MobileTrendLength(%v) = %d, want %d", c.days, got, c.want)
		}
	}
	days := typingstats.RecentDays(3, today)
	if len(days) != 3 || days[0].Key != "2025-12-30" || days[2].Key != "2026-01-01" || days[2].Label != "1月1日" {
		t.Errorf("recent days %+v", days)
	}
}

func TestActivityIgnoresShortDaysForTheFastest(t *testing.T) {
	s := typingstats.Statistics{
		Days: map[string]int64{"2025-12-30": 50, "2025-12-31": 400},
		DailyDetails: map[string]typingstats.Breakdown{
			"2025-12-30": {Characters: map[string]int64{"han": 50}},
			"2025-12-31": {Characters: map[string]int64{"han": 300, "latin": 50, "number": 50}},
		},
		DailyActive: map[string]int64{"2025-12-30": 30_000, "2025-12-31": 5 * 60_000},
	}
	a := typingstats.ActivityOf(s, "2026-01-01")
	if a.FastestDay != "2025-12-31" || a.FastestSpeed != 70 || a.BestDay != "2025-12-31" || a.CurrentStreak != 2 {
		t.Errorf("activity %+v", a)
	}
	if want := 400.0 / 5.5; math.Abs(a.AverageSpeed-want) > 1e-9 {
		t.Errorf("average speed %v, want %v", a.AverageSpeed, want)
	}
	speeds := typingstats.DailySpeeds(s, []string{"2025-12-30", "2025-12-31", "2026-01-01"})
	if !math.IsNaN(speeds[0]) || speeds[1] != 70 || !math.IsNaN(speeds[2]) {
		t.Errorf("daily speeds %v", speeds)
	}
}

func TestTheUsualDayAveragesEarlierFullDays(t *testing.T) {
	full := func(at int, v int64) []int64 { h := make([]int64, 24); h[at] = v; return h }
	hours := map[string][]int64{"2025-12-30": full(9, 10), "2025-12-31": full(9, 30), "2026-01-01": full(9, 100), "2025-12-29": make([]int64, 24), "2025-12-28": {1, 2}}
	usual, days := typingstats.Usual(hours, "2026-01-01")
	if days != 2 || usual[9] != 20 {
		t.Errorf("usual %v over %d days", usual, days)
	}
	if u, d := typingstats.Usual(nil, "2026-01-01"); u != nil || d != 0 {
		t.Error("no hours have a usual day")
	}
}

func TestTheDailyTableListsNewestFirst(t *testing.T) {
	s := typingstats.Statistics{
		Days:         map[string]int64{"2025-12-30": 10, "2025-12-31": 20, "2026-01-02": 5},
		DailyDetails: map[string]typingstats.Breakdown{"2025-12-31": {Characters: map[string]int64{"han": 12, "emoji": 3}}},
		DailyActive:  map[string]int64{"2025-12-31": 60_000},
	}
	rows := typingstats.DetailRows(s, "2026-01-01")
	if len(rows) != 2 || rows[0].Key != "2025-12-31" || rows[1].Key != "2025-12-30" {
		t.Fatalf("rows %+v", rows)
	}
	if rows[0].Han != 12 || rows[0].Other != 8 || rows[0].ActiveMs == nil || rows[0].Speed != 12 {
		t.Errorf("row %+v", rows[0])
	}
	if rows[1].ActiveMs != nil || rows[1].Other != 10 {
		t.Errorf("an unmeasured day %+v", rows[1])
	}
}

func TestDistributionsLeaveOutAIWhenTheHostHasNone(t *testing.T) {
	b := typingstats.Breakdown{Characters: map[string]int64{"han": 5}, Sources: map[string]int64{"quanpin": 3, "wubi": 1, "ai": 2, "reply": 1}}
	_, sources, modes := typingstats.Distributions(b, false)
	for _, s := range append(sources, modes...) {
		if s.ID == "ai" || s.ID == "reply" {
			t.Fatalf("%s is drawn without AI generation", s.ID)
		}
	}
	if modes[0].ID != "chinese" || modes[0].Count != 4 {
		t.Errorf("chinese mode %+v", modes[0])
	}
	characters, sources, modes := typingstats.Distributions(b, true)
	if len(characters) != 8 || len(sources) != 24 || len(modes) != 11 {
		t.Errorf("%d characters, %d sources, %d modes", len(characters), len(sources), len(modes))
	}
	scoped := typingstats.Scoped(typingstats.Statistics{Total: 10, Detail: b}, nil)
	if scoped.Characters["unknown"] != 5 || scoped.Sources["unknown"] != 3 {
		t.Errorf("unclassified %+v", scoped)
	}
}

func TestTheNoticeExplainsAnEmptyPage(t *testing.T) {
	m := locales.In("zh-Hans")
	at := int64(1767225600000)
	format := func(int64) string { return "2026/1/1 08:00:00" }
	on := typingstats.Statistics{Enabled: true}
	if got := typingstats.AvailabilityNotice(m, typingstats.Status{Statistics: typingstats.Statistics{}}, false, format); got != "" {
		t.Errorf("recording off explains %q", got)
	}
	if got := typingstats.AvailabilityNotice(m, typingstats.Status{Statistics: on, Availability: "neverWritten"}, true, format); got != m.NeverWrittenIos() {
		t.Errorf("never written on iOS %q", got)
	}
	if got := typingstats.AvailabilityNotice(m, typingstats.Status{Statistics: on, Availability: "ready", LastWritten: &at}, false, format); got != m.WrittenZero("2026/1/1 08:00:00") {
		t.Errorf("zero after a write %q", got)
	}
	if got := typingstats.AvailabilityNotice(m, typingstats.Status{Statistics: on, Availability: "ready"}, false, format); got != m.CreatedEmpty() {
		t.Errorf("created %q", got)
	}
	counted := typingstats.Statistics{Enabled: true, Total: 3}
	if got := typingstats.AvailabilityNotice(m, typingstats.Status{Statistics: counted, Availability: "ready"}, true, format); got != "" {
		t.Errorf("counted statistics explain %q", got)
	}
}
