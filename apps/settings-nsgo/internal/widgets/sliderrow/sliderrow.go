// Package sliderrow is a settings row with a slider whose value is committed once the user settles on it, so a drag saves once instead of once per step.
package sliderrow

import (
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/widgets/row"
)

// Settle is how long a slider must rest before its value is committed. ui.Slider reports every step of a drag and has no end event (base.Slider's OnChangeEnd is not passed through), so the row waits for the value to stop moving.
const Settle = 400 * time.Millisecond

// Row sets a number in [Min, Max] by Step.
type Row struct {
	Title string
	Help  []string
	// Value is the committed value, as the preferences hold it.
	Value func() float64
	// OnCommit receives the value the user settled on.
	OnCommit func(float64)
	Min, Max float64
	Step     float64
	// Format writes a value for the always-visible current value and for screen readers, such as "600ms".
	Format   func(float64) string
	Disabled func() bool
	TestID   string
}

// Render implements core.Node.
func (r Row) Render(cx *core.Scope) core.Node {
	// dragging holds the value shown while the user moves the slider and until it is committed.
	dragging := core.NewSignal(cx, false)
	draft := core.NewSignal(cx, core.Untracked(cx, r.Value))
	shown := func() float64 {
		if dragging.Get() {
			return draft.Get()
		}
		return r.Value()
	}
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
		stop = cx.AfterFunc(Settle, func() {
			stop = nil
			v := draft.GetUntracked()
			if v != core.Untracked(cx, r.Value) && r.OnCommit != nil {
				r.OnCommit(v)
			}
			dragging.Set(false)
		})
	}
	format := r.Format
	if format == nil {
		format = func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	}
	slider := ui.Slider{Value: shown, OnChange: change, Min: r.Min, Max: r.Max, Step: r.Step, Disabled: r.Disabled,
		Label: r.Title, ValueText: format, Style: core.Style{FlexGrow: 1}}
	if r.TestID != "" {
		slider.TestID = r.TestID + "-slider"
	}
	return row.Row{Title: r.Title, Help: r.Help, Status: func() string { return format(shown()) }, Disabled: r.Disabled,
		Stacked: true, TestID: r.TestID, Control: slider}
}
