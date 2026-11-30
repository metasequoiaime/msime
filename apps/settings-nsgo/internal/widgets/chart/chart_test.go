package chart_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/widgets/chart"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestNumbersAreWrittenAsZhCN(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -1200: "-1,200"} {
		if got := chart.Number(n); got != want {
			t.Errorf("Number(%d) = %q, want %q", n, got, want)
		}
	}
	if got := chart.Percent(1, 3); got != "33.3%" {
		t.Errorf("Percent(1, 3) = %q", got)
	}
	if got := chart.Percent(5, 0); got != "—" {
		t.Errorf("Percent of nothing = %q", got)
	}
	if chart.Round(87.5) != 88 || chart.Round(math.NaN()) != 0 {
		t.Error("Round does not round half away from zero or keep NaN out")
	}
}

func TestTheAverageSkipsDaysWithoutInput(t *testing.T) {
	if got := chart.RecordedAverage([]int64{0, 300, 0, 900}); got != 600 {
		t.Errorf("average %v, want 600", got)
	}
	if got := chart.RecordedAverage([]int64{0, 0}); got != 0 {
		t.Errorf("average of empty days %v", got)
	}
	if chart.Peak() != 1 || chart.Peak(0, 7, 3) != 7 {
		t.Error("Peak is not at least 1 or not the largest")
	}
}

func TestTheSpeedScaleStartsNearTheSlowestDay(t *testing.T) {
	top, bottom := chart.SpeedRange([]float64{100, 85}, 88)
	if top != 103 || bottom != 80 {
		t.Errorf("range %v..%v, want 80..103", bottom, top)
	}
	top, bottom = chart.SpeedRange([]float64{2}, 2)
	if top != 3 || bottom != 1 {
		t.Errorf("a single slow day's range %v..%v, want 1..3", bottom, top)
	}
}

func TestTheSpeedLineLiftsAtUnmeasuredDays(t *testing.T) {
	nan := math.NaN()
	values := []float64{1, nan, 2, 3, nan, 4}
	if got := chart.Segments(values); !slices.Equal(got, [][2]int{{0, 1}, {2, 4}, {5, 6}}) {
		t.Errorf("segments %v", got)
	}
	if got := chart.Dotted(values, 30); !slices.Equal(got, []bool{true, false, true, true, false, true}) {
		t.Errorf("short range dots %v", got)
	}
	if got := chart.Dotted(values, 90); !slices.Equal(got, []bool{true, false, false, false, false, true}) {
		t.Errorf("long range dots %v, want only the lone points", got)
	}
}

func TestTheLongTrendDrawsTheSevenDayAverage(t *testing.T) {
	got := chart.SevenDayAverage([]int64{7, 0, 0, 0, 0, 0, 0, 14})
	if got[0] != 7 || got[1] != 3.5 || got[6] != 1 || got[7] != 2 {
		t.Errorf("seven-day average %v", got)
	}
}

func TestSmallSlicesKeepAVisibleAngle(t *testing.T) {
	got := chart.Sweeps([]int64{1000, 1})
	if got[1] != 5 || got[0] != 355 {
		t.Errorf("sweeps %v, want [355 5]", got)
	}
	got = chart.Sweeps([]int64{1, 1, 2})
	if got[0] != 90 || got[1] != 90 || got[2] != 180 {
		t.Errorf("proportional sweeps %v", got)
	}
}

func TestPressingABarChoosesItsDay(t *testing.T) {
	days := []chart.Day{{Key: "2026-01-01", Label: "1月1日"}, {Key: "2026-01-02", Label: "1月2日"}}
	var chosen []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		selected := core.NewSignal(cx, "")
		return core.View{Style: core.Style{Width: core.Pt(400)}, Children: []core.Node{
			chart.Bars{Days: func() []chart.Day { return days }, Counts: func() []int64 { return []int64{3, 9} }, Selected: selected.Get, TestID: "bars",
				ColumnLabel: func(d chart.Day, n int64) string { return d.Label },
				OnSelect:    func(key string) { chosen = append(chosen, key); selected.Set(key) }},
			chart.Donut{Label: "构成", TestID: "donut", Slices: func() []chart.Slice {
				return []chart.Slice{{Count: 3, Color: core.RGB(0x19a78d)}, {Count: 0, Color: core.RGB(0x4c8ee8)}, {Count: 9, Color: core.RGB(0x7772df)}}
			}},
			chart.Ranks{TestID: "ranks", Total: 12, Rows: []chart.Rank{{ID: "a", Title: "全拼", Count: 9, Label: "全拼 9"}, {ID: "b", Title: "五笔", Count: 3, Label: "五笔 3"}}},
		}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans"}), nsgotest.Size(500, 700))
	app.Press("bars-2026-01-02")
	app.WaitUntil(time.Second, func() bool { return len(chosen) == 1 })
	if chosen[0] != "2026-01-02" {
		t.Errorf("chose %v", chosen)
	}
	app.Find("label:1月1日")
	app.Find("donut")
	app.Find("ranks-a >> text:75.0%")
	app.Find("ranks-b >> text:25.0%")
}
