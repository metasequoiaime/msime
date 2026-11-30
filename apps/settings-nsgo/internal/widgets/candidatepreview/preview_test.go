package candidatepreview_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/widgets/candidatepreview"
	"msime/settings-nsgo/internal/widgets/candidatepreview/previewtest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func show(t *testing.T, look candidatepreview.Look) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return candidatepreview.Preview{Look: func() candidatepreview.Look { return look }, Label: "候选窗口预览", TestID: "p"}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans"}), nsgotest.Size(600, 600))
}

func TestThePreviewDrawsTheSamplesInThePalette(t *testing.T) {
	surface := "#223344"
	look := candidatepreview.Look{Colors: candidatepreview.Fill(&candidatepreview.Palette{Surface: &surface}, false), Count: 3,
		Preedit: true, Helpcode: true, Brand: true,
		Window: candidatepreview.Window{FontSize: 18, PreeditFontSize: 15, ScalePercent: 100, OpacityPercent: 100}}
	app := show(t, look)
	app.Find("label:候选窗口预览")
	if app.Find("p-card").Style.Background != core.RGB(0x223344) {
		t.Errorf("surface %v", app.Find("p-card").Style.Background)
	}
	for _, text := range []string{"text:ni'mf", "text:你们", "text:尼", "text:(rR)"} {
		app.Find(text)
	}
	if app.Exists("text:妮") {
		t.Error("more samples than the count")
	}
	app.Find("p-selected-bar")
}

func TestThePreviewHidesWhatTheLookTurnsOff(t *testing.T) {
	bar := false
	look := candidatepreview.Look{Colors: candidatepreview.Fill(&candidatepreview.Palette{ShowSelectedBar: &bar}, true), Count: 9,
		Horizontal: true, Window: candidatepreview.Window{FontSize: 18, PreeditFontSize: 15, ScalePercent: 150, OpacityPercent: 50}}
	app := show(t, look)
	if app.Exists("p-preedit") || app.Exists("text:(rR)") || app.Exists("p-selected-bar") {
		t.Error("a hidden part is drawn")
	}
	app.Find("text:拧")
	// Half the opacity fades the card's fill.
	if got := app.Find("p-card").Style.Background; got == candidatepreview.Fill(nil, true).Surface {
		t.Errorf("the opacity did not fade the surface: %v", got)
	}
}

func TestASkinsArtIsDrawnAroundTheCard(t *testing.T) {
	deco := core.ImageSource{Data: previewtest.PNG(4, 2)}
	panel := core.ImageSource{Data: previewtest.PNG(30, 30)}
	look := candidatepreview.Look{Colors: candidatepreview.Fill(nil, false), Count: 2, Preedit: true,
		Window: candidatepreview.Window{FontSize: 18, PreeditFontSize: 15, ScalePercent: 100, OpacityPercent: 100},
		Art: &candidatepreview.Art{Decoration: &deco, DecorationTop: 20, DecorationWidth: 40, DecorationAlign: "left",
			Panel: &candidatepreview.Panel{Image: panel, Pixels: core.Size{Width: 30, Height: 30}, Slice: candidatepreview.Edges{Top: 10, Right: 10, Bottom: 10, Left: 10},
				Width: candidatepreview.Edges{Top: 8, Right: 8, Bottom: 8, Left: 8}, Fill: true}}}
	app := show(t, look)
	app.Find("p-decoration")
	app.Find("p-panel")
	if app.Find("p-card").Style.Background != 0 {
		t.Error("the panel's card still paints its own fill")
	}
}

func TestFontListQuotesEachFamilyOnce(t *testing.T) {
	if got := candidatepreview.FontList("Segoe UI", "Noto Sans SC", "Segoe UI", ""); got != `"Segoe UI", "Noto Sans SC"` {
		t.Errorf("FontList = %s", got)
	}
}
