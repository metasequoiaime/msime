package appearance

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/appearance/locales"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/sliderrow"
)

// segmented is a row whose control is a segmented choice, for a few short options that read best side by side (SegmentedRow).
type segmented struct {
	Title    string
	Help     []string
	Status   func() string
	Options  []ui.Option[string]
	Value    func() string
	OnChange func(string)
	TestID   string
}

func (s segmented) Render(*core.Scope) core.Node {
	tabs := ui.Tabs[string]{Variant: ui.TabsSegmented, Options: s.Options, Value: s.Value, OnChange: s.OnChange, Label: s.Title}
	if s.TestID != "" {
		tabs.TestID = s.TestID + "-segments"
	}
	return row.Row{Title: s.Title, Help: s.Help, Status: s.Status, TestID: s.TestID, Control: tabs}
}

// followSlider is a slider for an override that can also follow the skin and the host: the slider rests on Followed while the value is unset, moving it sets the value once the user settles (sliderrow.Settle), and the 跟随皮肤 button clears it.
type followSlider struct {
	Title string
	Help  []string
	// Value is the override, ok false while it follows.
	Value    func() (int, bool)
	Followed int
	Max      int
	// FollowText is the status while the value follows.
	FollowText string
	OnChange   func(value int, set bool)
	TestID     string
}

// override is the value and whether it is set, in one comparable value for core.Untracked.
type override struct {
	value int
	set   bool
}

func (f followSlider) override() override {
	v, ok := f.Value()
	return override{v, ok}
}

func (f followSlider) Render(cx *core.Scope) core.Node {
	dragging := core.NewSignal(cx, false)
	draft := core.NewSignal(cx, 0.0)
	current := func() float64 {
		if v, ok := f.Value(); ok {
			return float64(v)
		}
		return float64(f.Followed)
	}
	shown := func() float64 {
		if dragging.Get() {
			return draft.Get()
		}
		return current()
	}
	following := func() bool { return !dragging.Get() && !f.override().set }
	var stop func() bool
	cx.Cleanup(func() {
		if stop != nil {
			stop()
		}
	})
	change := func(v float64) {
		draft.Set(v)
		dragging.Set(true)
		if stop != nil {
			stop()
		}
		stop = cx.AfterFunc(sliderrow.Settle, func() {
			stop = nil
			v := int(draft.GetUntracked())
			if cur := core.Untracked(cx, f.override); !cur.set || cur.value != v {
				f.OnChange(v, true)
			}
			dragging.Set(false)
		})
	}
	text := func(v float64) string {
		if following() {
			return f.FollowText
		}
		return locales.Points(cx, strconv.Itoa(int(v)))
	}
	slider := ui.Slider{Value: shown, OnChange: change, Min: 0, Max: float64(f.Max), Step: 1, Label: f.Title, ValueText: text,
		Style: core.Style{FlexGrow: 1}}
	reset := ui.Button{Text: locales.FollowSkin(cx), Label: locales.FollowSkinLabel(cx, f.Title), Variant: ui.ButtonSecondary,
		Disabled: following,
		OnPress: func() {
			if core.Untracked(cx, f.override).set {
				f.OnChange(0, false)
			}
		}}
	if f.TestID != "" {
		slider.TestID = f.TestID + "-slider"
		reset.TestID = f.TestID + "-follow"
	}
	return row.Row{Title: f.Title, Help: f.Help, Status: func() string { return text(shown()) }, Stacked: true, TestID: f.TestID,
		Control: core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{slider, reset}}}
}
