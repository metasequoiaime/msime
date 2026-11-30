package toolbarpreview_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/widgets/candidatepreview"
	"msime/settings-nsgo/internal/widgets/toolbarpreview"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func show(t *testing.T, look toolbarpreview.Look) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return toolbarpreview.Preview{Look: func() toolbarpreview.Look { return look }, Label: "悬浮工具栏预览", TestID: "tb"}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))
}

func TestTheSampleShowsTheButtonsThePreferencesShow(t *testing.T) {
	app := show(t, toolbarpreview.Look{Shown: map[string]bool{toolbarpreview.Language: true, toolbarpreview.Emoji: true},
		ScalePercent: 100, IconSize: 24, Colors: candidatepreview.Fill(nil, false)})
	app.Find("label:悬浮工具栏预览")
	app.Find("tb-english_mode")
	app.Find("tb-emoji")
	for _, hidden := range []string{"tb-fullwidth", "tb-settings", "tb-screen_keyboard"} {
		if app.Exists(hidden) {
			t.Errorf("%s shows", hidden)
		}
	}
}

func TestWithoutPreferencesTheUpstreamSampleShows(t *testing.T) {
	app := show(t, toolbarpreview.Look{Colors: candidatepreview.Fill(nil, true)})
	app.Find("tb-settings")
	if app.Exists("tb-screen_keyboard") {
		t.Error("the screen keyboard shows in the default sample")
	}
}

func TestAPackagesToolbarColoursGoOverTheTheme(t *testing.T) {
	bg := "#102030"
	radius := float32(12)
	app := show(t, toolbarpreview.Look{Colors: candidatepreview.Fill(nil, false), Package: &candidatepreview.ToolbarColors{Background: &bg}, Radius: &radius, ScalePercent: 150})
	bar := app.Find("tb-bar")
	if bar.Style.Background != core.RGB(0x102030) {
		t.Errorf("background %v", bar.Style.Background)
	}
	if bar.Style.CornerRadius != 18 {
		t.Errorf("radius %v, want the package's 12 at 150%%", bar.Style.CornerRadius)
	}
}
