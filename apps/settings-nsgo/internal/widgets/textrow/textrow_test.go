package textrow_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/widgets/textrow"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestOnlyValidTextIsCommittedOnReturn(t *testing.T) {
	var commits []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		v := core.NewSignal(cx, "127.0.0.1:7890")
		return textrow.Row{Title: "网络代理", Value: v.Get, TestID: "proxy",
			Validate: func(s string) string {
				if s != "" && len(s) < 5 {
					return "地址太短"
				}
				return ""
			},
			OnCommit: func(s string) {
				commits = append(commits, s)
				v.Set(s)
			}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(500, 200))
	app.Clear("proxy-input")
	app.Type("proxy-input", "a:1\n")
	if len(commits) != 0 || app.Find("proxy-problem").Text != "地址太短" {
		t.Fatalf("an invalid value: commits %v", commits)
	}
	app.Type("proxy-input", "0080\n")
	if len(commits) != 1 || commits[0] != "a:10080" {
		t.Fatalf("commits = %v", commits)
	}
	if app.Exists("proxy-problem") {
		t.Error("the problem stays after a valid commit")
	}
}
