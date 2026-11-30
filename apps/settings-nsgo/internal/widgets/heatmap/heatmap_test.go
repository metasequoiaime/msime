package heatmap_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/widgets/heatmap"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestLevelsAreQuartersOfTheLargestCount(t *testing.T) {
	for _, c := range []struct {
		count, max int64
		want       int
	}{{0, 10, 0}, {1, 10, 1}, {25, 100, 1}, {26, 100, 2}, {75, 100, 3}, {76, 100, 4}, {100, 100, 4}, {5, 0, 4}} {
		if got := heatmap.Level(c.count, c.max); got != c.want {
			t.Errorf("Level(%d, %d) = %d, want %d", c.count, c.max, got, c.want)
		}
	}
}

func TestTheCalendarEndsWithThisWeek(t *testing.T) {
	// A Wednesday: the last column runs Monday 5 to Sunday 11, and days after today are future.
	today := time.Date(2026, 1, 7, 15, 0, 0, 0, time.UTC)
	weeks := heatmap.Weeks(map[string]int64{"2026-01-07": 12, "2025-12-01": 3}, today)
	if len(weeks) != 53 || len(weeks[0]) != 7 {
		t.Fatalf("%d weeks of %d days", len(weeks), len(weeks[0]))
	}
	last := weeks[52]
	if last[0].Key != "2026-01-05" || last[2].Key != "2026-01-07" || last[2].Count != 12 || last[2].Future || !last[3].Future {
		t.Errorf("last week %+v", last)
	}
	if first := weeks[0][0]; first.Key != "2025-01-06" || first.Label != "1月6日" {
		t.Errorf("first day %+v", first)
	}
	if heatmap.Maximum(weeks) != 12 {
		t.Errorf("maximum %d", heatmap.Maximum(weeks))
	}
	labels := heatmap.MonthLabels(weeks)
	var found bool
	for i, l := range labels {
		if l == "12月" {
			found = true
			if weeks[i][0].Key != "2025-12-01" {
				t.Errorf("12月 labels the week of %s", weeks[i][0].Key)
			}
		}
	}
	if !found {
		t.Errorf("no 12月 label in %v", labels)
	}
}

func TestKeysAreNamedForTheirPlatform(t *testing.T) {
	cases := map[[2]string]string{
		{"KeyA", ""}: "A", {"Digit7", ""}: "7", {"F11", ""}: "F11", {"Numpad3", ""}: "小键盘 3", {"Nine5", ""}: "九宫格 5",
		{"Nine1", ""}: "九宫格 1（标点）", {"EighteenAB", ""}: "18 键 AB", {"FourteenQW", ""}: "14 键 QW", {"Space", ""}: "空格",
		{"MetaLeft", "macos"}: "左 Command", {"MetaRight", "linux"}: "右 Super", {"MetaLeft", "windows"}: "左 Win",
		{"AltLeft", "macos"}: "左 Option", {"ControlRight", "windows"}: "右 Ctrl", {"ControlLeft", "macos"}: "左 Control", {"Mystery", ""}: "Mystery",
	}
	for in, want := range cases {
		if got := heatmap.KeyLabel(in[0], in[1]); got != want {
			t.Errorf("KeyLabel(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
}

func TestTheModelPlacesCountsOnTheChosenBoard(t *testing.T) {
	m := heatmap.NewModel(map[string]int64{"KeyA": 9, "KeyB": 9, "ArrowUp": 2, "Space": 4}, false, "macos")
	if m.Layout != heatmap.LayoutANSI || m.Total != 24 || m.Maximum != 9 || m.NineRows != nil {
		t.Fatalf("model %+v", m)
	}
	if len(m.Others) != 1 || m.Others[0].Code != "ArrowUp" || m.Others[0].Label != "上箭头" {
		t.Errorf("others %+v", m.Others)
	}
	if len(m.Top) != 4 || m.Top[0].Code != "KeyA" || m.Top[1].Code != "KeyB" || m.Top[2].Code != "Space" {
		t.Errorf("top %+v", m.Top)
	}
	var meta heatmap.Key
	for _, k := range m.Rows[5] {
		if k.Code == "MetaLeft" {
			meta = k
		}
	}
	if meta.Label != "⌘" || meta.Name != "左 Command" {
		t.Errorf("the mac's meta key %+v", meta)
	}
	touch := heatmap.NewModel(map[string]int64{"Nine2": 3, "SoftSymbol": 1}, false, "linux")
	if touch.Layout != heatmap.LayoutTouch || touch.NineRows == nil || len(touch.Others) != 0 {
		t.Errorf("a soft key's model %+v", touch)
	}
	if heatmap.NewModel(nil, true, "ios").Layout != heatmap.LayoutTouch {
		t.Error("a phone draws the ANSI board")
	}
}

func TestScopedKeysSumTheDaysInScope(t *testing.T) {
	daily := heatmap.DailyKeys{"2026-01-01": {"KeyA": 2, "KeyB": 0}, "2026-01-02": {"KeyA": 3}}
	if got := heatmap.ScopedKeys(daily, nil); got["KeyA"] != 5 || len(got) != 1 {
		t.Errorf("whole history %v", got)
	}
	if got := heatmap.ScopedKeys(daily, []string{"2026-01-02", "2026-01-09"}); got["KeyA"] != 3 {
		t.Errorf("one day %v", got)
	}
}

func TestTheCalendarAndTheKeyboardRender(t *testing.T) {
	var chosen string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		selected := core.NewSignal(cx, "")
		return core.View{Children: []core.Node{
			heatmap.Calendar{Days: func() map[string]int64 { return map[string]int64{"2026-01-01": 5} }, Today: cx.WallTime, Selected: selected.Get, TestID: "calendar",
				OnSelect: func(k string) { chosen = k; selected.Set(k) }},
			heatmap.Keyboard{TestID: "keys", Model: func() heatmap.Model {
				return heatmap.NewModel(map[string]int64{"KeyQ": 7, "Nine3": 2, "SoftEmoji": 1}, true, "android")
			}},
		}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans"}), nsgotest.Size(1200, 900))
	app.Find("label:热力图：1月1日，5 字符")
	app.Press("calendar-2026-01-01")
	app.WaitUntil(time.Second, func() bool { return chosen == "2026-01-01" })
	app.Find("label:Q，7 次")
	app.Find("keys-nine-Nine3")
	app.Find("keys-other-SoftEmoji")
	app.Find("keys-top-KeyQ >> text:7 次")
}
