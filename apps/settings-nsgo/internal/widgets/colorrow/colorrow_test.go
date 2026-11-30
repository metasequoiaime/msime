package colorrow_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/widgets/colorrow"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestHexRoundTrips(t *testing.T) {
	for _, s := range []string{"#2C7A4B", "#000000", "#FFFFFF", "#1976D2"} {
		c, ok := colorrow.ParseHex(s)
		if !ok || colorrow.FormatHex(c) != s {
			t.Errorf("%s -> %v -> %s", s, ok, colorrow.FormatHex(c))
		}
	}
	if c, ok := colorrow.ParseHex("1976d2"); !ok || colorrow.FormatHex(c) != "#1976D2" {
		t.Error("a hex without # or in lower case")
	}
	for _, bad := range []string{"", "#12345", "#1234567", "#GGGGGG", "red"} {
		if _, ok := colorrow.ParseHex(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestTheCurrentColorStaysVisible(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		v := core.NewSignal(cx, "")
		return colorrow.Row{Title: "笔迹颜色", Value: v.Get, Default: "#1976d2", OnChange: v.Set, TestID: "ink"}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}))
	if app.Find("ink-status").Text != "#1976D2" {
		t.Errorf("status = %q, want the default in upper case", app.Find("ink-status").Text)
	}
	app.Find("ink-well")
}
