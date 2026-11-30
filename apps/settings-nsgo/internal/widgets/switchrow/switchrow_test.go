package switchrow_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/widgets/switchrow"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestTheSwitchAloneIsDisabled(t *testing.T) {
	var on, locked *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		on = core.NewSignal(cx, false)
		locked = core.NewSignal(cx, false)
		return switchrow.Row{Title: "剪贴板历史", Help: []string{"记录复制过的文字。"}, Checked: on.Get, OnChange: on.Set,
			Disabled: locked.Get, Status: func() string { return "登录后可用" }, TestID: "history"}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(500, 200))
	app.Press("history-switch")
	if !on.Get() {
		t.Fatal("the switch did not turn on")
	}
	locked.Set(true)
	app.Settle()
	if app.Enabled("history-switch") || !app.Enabled("label:剪贴板历史的说明") {
		t.Error("a disabled row must disable its switch and keep its ?")
	}
	if app.Find("history-status").Text != "登录后可用" {
		t.Error("the precondition is not visible")
	}
}
