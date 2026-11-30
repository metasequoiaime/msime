package packrow_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/widgets/packrow"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestActionsFollowThePacksState(t *testing.T) {
	var state *core.Signal[packrow.State]
	var installs, cancels, removes int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, packrow.State{})
		return packrow.Row{Title: "五笔词库", Meta: func() string { return "12 MB" }, State: state.Get, TestID: "wubi",
			OnInstall: func() { installs++ }, OnCancel: func() { cancels++ }, OnRemove: func() { removes++ }, OnUpdate: func() {}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(600, 200))
	if got := app.Find("wubi-status").Text; got != "未安装 · 12 MB" {
		t.Errorf("status = %q", got)
	}
	app.Press("wubi-install")
	state.Set(packrow.State{Busy: true, Progress: 0.25})
	app.Settle()
	if got := app.Find("wubi-status").Text; got != "25% · 12 MB" {
		t.Errorf("status while downloading = %q", got)
	}
	app.Find("wubi-progress")
	app.Press("wubi-cancel")
	state.Set(packrow.State{Installed: true, Update: true})
	app.Settle()
	app.Find("wubi-update")
	app.Press("wubi-remove")
	state.Set(packrow.State{Installed: true, Problem: "下载失败"})
	app.Settle()
	if app.Find("wubi-problem").Text != "下载失败" || app.Exists("wubi-update") {
		t.Error("the failure or a stale update button")
	}
	if installs != 1 || cancels != 1 || removes != 1 {
		t.Errorf("installs %d cancels %d removes %d", installs, cancels, removes)
	}
}

// A download reports progress many times a second; a press of 取消 that spans a report still cancels.
func TestCancelHoldsAcrossProgressReports(t *testing.T) {
	var state *core.Signal[packrow.State]
	cancels := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = core.NewSignal(cx, packrow.State{Busy: true, Progress: 0.1})
		return packrow.Row{Title: "五笔词库", State: state.Get, TestID: "wubi", OnInstall: func() {}, OnCancel: func() { cancels++ }}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(600, 200))
	// The report lands while the press is dispatched, as one from the pump does.
	app.Post(func() { state.Set(packrow.State{Busy: true, Progress: 0.5}) })
	app.Press("wubi-cancel")
	if cancels != 1 {
		t.Fatalf("%d cancels, want the press to hold", cancels)
	}
	if got := app.Find("wubi-status").Text; got != "50%" {
		t.Errorf("status = %q, want the new progress", got)
	}
}
