package filerow_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/widgets/filerow"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestPickingAFile(t *testing.T) {
	var path *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		path = core.NewSignal(cx, "")
		return filerow.Row{Title: "导入词库", Value: path.Get, Types: []string{".txt", ".scel"}, TestID: "import",
			OnPick: func(f core.File) { path.Set(f.Path) }}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(500, 200))
	if app.Find("import-status").Text != "未选择" {
		t.Errorf("status = %q", app.Find("import-status").Text)
	}
	app.PickFiles = func(r core.FilesRequest) []core.File {
		if len(r.Types) != 2 || r.Limit != 1 {
			t.Errorf("request = %+v", r)
		}
		return []core.File{{Name: "words.txt", Path: "/Users/u/words.txt"}}
	}
	app.Press("import-choose")
	app.Settle()
	if path.Get() != "/Users/u/words.txt" || app.Find("import-status").Text != "/Users/u/words.txt" {
		t.Errorf("picked %q", path.Get())
	}
}
