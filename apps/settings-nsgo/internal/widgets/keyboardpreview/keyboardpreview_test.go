package keyboardpreview

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestEveryRowFillsTheWidthBetweenTheInsets(t *testing.T) {
	g := SkinGeometry(false, DefaultKeySpacing, DefaultRowSpacing, 0)
	placed := Place(DesktopRows(), g)
	rows := map[float64][]Placed{}
	for _, p := range placed {
		rows[p.Y] = append(rows[p.Y], p)
	}
	if len(rows) != 5 {
		t.Fatalf("%d rows, want the desktop keyboard's 5", len(rows))
	}
	for y, r := range rows {
		first, last := r[0], r[len(r)-1]
		if !near(first.X, g.Inset) || !near(last.X+last.W, g.Width-g.Inset) {
			t.Errorf("row at %v spans %v..%v, want %v..%v", y, first.X, last.X+last.W, g.Inset, g.Width-g.Inset)
		}
	}
	h := RowHeight(5, g)
	if !near(placed[0].H, h) || !near(h, (g.Height-g.Top-g.Bottom-4*g.RowGap)/5) {
		t.Errorf("key height %v, row height %v", placed[0].H, h)
	}
}

func TestTheHomeRowInsetTakesWidthAndDrawsNothing(t *testing.T) {
	g := SkinGeometry(true, DefaultKeySpacing, DefaultRowSpacing, 0)
	var home []Placed
	for _, p := range Place(TouchRows(), g) {
		if p.Key.ID == "KeyA" || p.Key.ID == "KeyL" {
			home = append(home, p)
		}
	}
	if len(home) != 2 || home[0].X <= g.Inset || home[1].X+home[1].W >= g.Width-g.Inset {
		t.Fatalf("the home row is not inset half a key on both sides: %+v", home)
	}
}

func TestSpacingAndHeightFollowTheSlidersWithinTheirRange(t *testing.T) {
	g := SkinGeometry(true, 45, 100, 30)
	if !near(g.KeyGap, 4+4.5-6) || !near(g.RowGap, 4+10-7) || !near(g.Height, 430) || g.Width != 700 {
		t.Errorf("geometry %+v", g)
	}
	clamped := SkinGeometry(false, 999, -5, 99)
	if !near(clamped.KeyGap, 4) || !near(clamped.RowGap, 4+4-7) || !near(clamped.Height, 448) {
		t.Errorf("out-of-range values are not clamped: %+v", clamped)
	}
}

func TestASpanningKeyCoversTheRowsBelowAndAStackSplitsItsHeight(t *testing.T) {
	g := Geometry{Width: 100, Height: 100, KeyGap: 0, RowGap: 10}
	rows := [][]Key{
		{{Weight: 1, ID: "Side", Rows: 3, Stack: []string{"，", "。", "？", "！"}}, K("A", 1, "A", ToneCharacter), {Face: "↵", Weight: 1, ID: "Enter", Rows: 2}},
		{Gap(1), K("B", 1, "B", ToneCharacter), Gap(1)},
		{Gap(1), K("C", 1, "C", ToneCharacter), K("D", 1, "D", ToneCharacter)},
	}
	h := RowHeight(3, g)
	var side, enter []Placed
	for _, p := range Place(rows, g) {
		switch p.Key.ID {
		case "Side":
			side = append(side, p)
		case "Enter":
			enter = append(enter, p)
		}
	}
	if len(enter) != 1 || !near(enter[0].H, 2*h+10) {
		t.Errorf("the return key spans %+v, want 2 rows and a gap (%v)", enter, 2*h+10)
	}
	full := 3*h + 20
	if len(side) != 4 || !near(side[3].Y+side[3].H-side[0].Y, full) || !near(side[1].Y-side[0].Y, side[0].H+10) {
		t.Errorf("the stack does not split %v into four with the row gap: %+v", full, side)
	}
}

func catalog(t *testing.T) Themes {
	t.Helper()
	var th Themes
	raw := `{"themes":[{"id":"system"},{"id":"native","platforms":["ios"]},
		{"id":"light","keyboard":{"background":"#E4E6EA","key":"#FFFFFF","text":"#1A1A1A","accent":"#005FB8","function_key":"#C8CCD3","on_accent":"#FFFFFF"}},
		{"id":"night","keyboard":{"background":"#0F1B22","key":"#1D3340","text":"#E6F1F4","accent":"#4FD1C5","function_key":"#15252E","on_accent":"#000000"}},
		{"id":"custom"}],"default":"system"}`
	if err := json.Unmarshal([]byte(raw), &th); err != nil {
		t.Fatal(err)
	}
	return th
}

func TestABuiltInThemePaintsItsCatalogKeyboard(t *testing.T) {
	p := catalog(t).Palette("night", nil, "android", false)
	if p.Background != core.RGB(0x0F1B22) || p.Key != core.RGB(0x1D3340) || p.Action != core.RGB(0x15252E) || p.ActionText != core.RGB(0xE6F1F4) {
		t.Errorf("night paints %+v", p)
	}
}

func TestNativeIsTheSystemKeyboardWhereThePlatformLacksIt(t *testing.T) {
	th := catalog(t)
	if th.Palette("native", nil, "android", true) != systemPalettes[true] {
		t.Error("native outside iOS does not draw as system")
	}
	if th.Palette("native", nil, "ios", false) != nativePalettes[false] {
		t.Error("native on iOS does not draw its tokens")
	}
	if th.Palette("unknown", nil, "macos", false) != systemPalettes[false] {
		t.Error("an unknown theme does not draw as system")
	}
}

func TestACustomThemeDrawsItsKeyboardDesignOrElseItsBase(t *testing.T) {
	th := catalog(t)
	design := map[string]any{"background": json.Number("1193046"), "keyBackground": float64(0xFFFFFF), "keyForeground": float64(0),
		"accent": float64(0x2C7A4B), "actionBackground": float64(0x101010), "cornerRadius": float64(3), "borderWidth": float64(1)}
	p := th.Palette("custom", map[string]any{"keyboard": design, "base": "light"}, "ios", false)
	if p.Background != core.RGB(0x123456) || p.ActionText != core.RGB(0xFFFFFF) || p.Radius != 3 || p.Border != 1 || p.BorderColor != core.RGB(0x2C7A4B) {
		t.Errorf("custom design paints %+v", p)
	}
	if got := th.Palette("custom", map[string]any{"base": "light"}, "ios", false); got.Background != core.RGB(0xE4E6EA) {
		t.Errorf("a custom theme without a keyboard does not draw its base: %+v", got)
	}
}

func TestDraggingPicksOneAxisAndCommitsOnce(t *testing.T) {
	for _, tc := range []struct {
		dx, dy   float64
		key, row int
		picked   axis
	}{
		{2, 1, 60, 70, axisNone},
		{18, 3, KeySpacingMax, 70, axisKey},
		{-18, 3, 50, 70, axisKey},
		{3, 36, 60, 90, axisRow},
		{0, 900, 60, RowSpacingMax, axisRow},
	} {
		key, row, picked := dragged(60, 70, tc.dx, tc.dy, axisNone)
		if key != tc.key || row != tc.row || picked != tc.picked {
			t.Errorf("drag %v,%v: %d %d %v, want %d %d %v", tc.dx, tc.dy, key, row, picked, tc.key, tc.row, tc.picked)
		}
	}
	// Once picked, the axis stays even when the drag turns.
	if _, row, picked := dragged(60, 70, 300, 18, axisRow); picked != axisRow || row != 80 {
		t.Errorf("a row drag that turns sideways reads %d %v", row, picked)
	}
}

func TestDraggingThePictureShowsAndCommitsTheSpacing(t *testing.T) {
	var key, row *core.Signal[int]
	var commits [][2]int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		key, row = core.NewSignal(cx, 60), core.NewSignal(cx, 70)
		return core.View{Style: core.Style{Width: core.Pt(700)}, Children: []core.Node{Skin{Rows: TouchRows, Touch: true, KeyTenths: key.Get, RowTenths: row.Get,
			Height: func() int { return 0 }, Palette: func() Palette { return systemPalettes[false] }, TestID: "preview",
			Drag: &Drag{Key: key.Get, Row: row.Get, OnCommit: func(k, r int) {
				commits = append(commits, [2]int{k, r})
				key.Set(k)
				row.Set(r)
			}}}}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}), nsgotest.Size(720, 600))
	if got := app.Find("preview").Props.Label; got != "拖动预览调整键盘间距" {
		t.Errorf("the picture reads %q", got)
	}
	app.Pan("preview", core.Point{X: 1, Y: 2}, core.Point{X: 3, Y: 36})
	if len(commits) != 1 || commits[0] != [2]int{60, 90} {
		t.Fatalf("commits %v, want one row spacing of 90", commits)
	}
	app.Pan("preview", core.Point{X: 1, Y: 1})
	if len(commits) != 1 {
		t.Errorf("a drag that moved nothing committed: %v", commits)
	}
}

func TestHighlightedKeysAreRingedInTheAccent(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400)}, Children: []core.Node{Board{Rows: TouchRows, Geometry: CompactGeometry,
			Palette: func() Palette { return systemPalettes[false] }, Highlights: func() map[string]bool { return map[string]bool{"Space": true} },
			TestID: "board"}}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}), nsgotest.Size(420, 400))
	if app.Find("board-key-Space").Style.Outline.Width == 0 {
		t.Error("the space key is not ringed")
	}
	if app.Find("board-key-Comma").Style.Outline.Width != 0 {
		t.Error("an unchanged key is ringed")
	}
	if got := app.Find("board").Props.Label; got != "屏幕键盘完整布局预览" {
		t.Errorf("the picture reads %q", got)
	}
}

func TestFontsShrinkToFitTheirKey(t *testing.T) {
	if FontSize("Q", 60, 60) != 15 || FontSize("Caps Lock", 200, 60) != 12 {
		t.Errorf("sizes %v %v", FontSize("Q", 60, 60), FontSize("Caps Lock", 200, 60))
	}
	if s := FontSize("空格空格空格", 30, 60); s >= 12 {
		t.Errorf("a long face on a narrow key keeps %v", s)
	}
}
