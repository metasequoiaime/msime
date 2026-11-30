package sliderrow_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/widgets/sliderrow"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestADragCommitsOnceItSettles(t *testing.T) {
	var commits []float64
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value := core.NewSignal(cx, 600.0)
		return core.View{Style: core.Style{Padding: core.All(16), Width: core.Pt(360)}, Children: []core.Node{
			sliderrow.Row{Title: "识别等待时间", Min: 200, Max: 1500, Step: 100, Value: value.Get, TestID: "delay",
				Format: func(v float64) string { return strconv.Itoa(int(v)) + "ms" },
				OnCommit: func(v float64) {
					commits = append(commits, v)
					value.Set(v)
				}},
		}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(400, 200))
	if !app.Exists("text:600ms") {
		t.Fatal("the current value is not shown")
	}
	// A drag of a quarter of the track passes several steps; each reports a value, none commits.
	app.Drag("delay-slider-thumb", core.Point{X: 20}, core.Point{X: 40}, core.Point{X: 70})
	if len(commits) > 1 {
		t.Fatalf("committed %v during one drag", commits)
	}
	app.FastForward(sliderrow.Settle + 50*time.Millisecond)
	app.Settle()
	if len(commits) != 1 || commits[0] <= 600 || commits[0] > 1500 {
		t.Fatalf("commits = %v, want one value past 600", commits)
	}
	if want := strconv.Itoa(int(commits[0])) + "ms"; !app.Exists("text:" + want) {
		t.Fatalf("the row does not show the committed %s", want)
	}
}
