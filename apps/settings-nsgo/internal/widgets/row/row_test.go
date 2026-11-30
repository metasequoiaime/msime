package row_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/widgets/row"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func env(idiom core.Idiom) nsgotest.Option {
	return nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom})
}

// page is a group with a group "?" and one row whose control is disabled while off is set.
func page(off *bool) func(cx *core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		on := core.NewSignal(cx, false)
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{
			row.Group{Title: "书写", Help: []string{"这一组的说明。"}, TestID: "g", Rows: []core.Node{
				row.Row{Title: "识别等待时间", Help: []string{"停笔后等多久开始识别。"}, TestID: "r",
					Status:   func() string { return "600ms" },
					Disabled: func() bool { return *off },
					Control:  ui.Switch{Checked: on.Get, OnChange: on.Set, Label: "识别等待时间", TestID: "sw"}},
			}},
		}}
	}
}

func TestHelpHasTheTitlesLabelAndOpensOnHoverOnDesktop(t *testing.T) {
	off := false
	app := nsgotest.Start(t, page(&off), env(core.IdiomDesktop), nsgotest.Size(600, 400))
	app.Find("label:识别等待时间的说明")
	app.Find("label:书写的说明")
	if app.Exists("text:停笔后等多久开始识别。") {
		t.Fatal("the explanation shows before the ? is used")
	}
	if !app.Exists("text:600ms") {
		t.Fatal("the current value is not on the page")
	}
	app.Hover("label:识别等待时间的说明")
	app.FastForward(time.Second)
	app.WaitFor("text:停笔后等多久开始识别。", time.Second)
	app.HoverOut()
	app.FastForward(time.Second)
	app.Advance(time.Second) // the card fades out over frames
	app.WaitForGone("text:停笔后等多久开始识别。", time.Second)
}

func TestHelpPinsOnClickAndStaysPressableWhileTheRowIsDisabled(t *testing.T) {
	off := true
	app := nsgotest.Start(t, page(&off), env(core.IdiomDesktop), nsgotest.Size(600, 400))
	if app.Enabled("sw") {
		t.Fatal("the disabled row's switch is enabled")
	}
	if !app.Enabled("label:识别等待时间的说明") {
		t.Fatal("the disabled row's ? is disabled")
	}
	app.Press("label:识别等待时间的说明")
	app.WaitFor("text:停笔后等多久开始识别。", time.Second)
	app.HoverOut()
	app.FastForward(2 * time.Second)
	if !app.Exists("text:停笔后等多久开始识别。") {
		t.Fatal("a pinned explanation closed when the pointer left")
	}
	app.Press("label:识别等待时间的说明")
	app.FastForward(time.Second)
	app.WaitForGone("text:停笔后等多久开始识别。", time.Second)
}

func TestHelpOpensOnPressOnPhones(t *testing.T) {
	off := false
	app := nsgotest.Start(t, page(&off), env(core.IdiomPhone))
	app.Press("label:书写的说明")
	app.WaitFor("text:这一组的说明。", time.Second)
	app.Press("label:书写的说明")
	app.FastForward(time.Second)
	app.WaitForGone("text:这一组的说明。", time.Second)
}
