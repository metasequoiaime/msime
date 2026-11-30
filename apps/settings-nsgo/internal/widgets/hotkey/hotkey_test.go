package hotkey_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/widgets/hotkey"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestKeyNames(t *testing.T) {
	if len(hotkey.Keys) != 26+10+12+12 {
		t.Errorf("%d keys", len(hotkey.Keys))
	}
	for key, want := range map[string]string{"KeyA": "A", "Digit7": "7", "F12": "F12", "Semicolon": ";", "Backslash": "\\", "Space": "Space"} {
		if got := hotkey.KeyLabel(key); got != want {
			t.Errorf("KeyLabel(%s) = %q, want %q", key, got, want)
		}
	}
}

func TestBuildingAChord(t *testing.T) {
	var chord *core.Signal[hotkey.Chord]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		chord = core.NewSignal(cx, hotkey.Chord{Key: "KeyE", Ctrl: true})
		return hotkey.Row{Title: "切换中英文", Platform: hostenv.PlatformMacOS, Value: chord.Get, OnChange: chord.Set, TestID: "toggle"}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(600, 300))
	if got := app.Find("toggle-status").Text; got != "Ctrl+E" {
		t.Fatalf("status = %q", got)
	}
	app.Press("toggle-shift")
	app.Press("toggle-meta")
	if got := chord.Get(); !got.Shift || !got.Meta || !got.Ctrl || got.Key != "KeyE" {
		t.Fatalf("chord = %+v", got)
	}
	if got := app.Find("toggle-status").Text; got != "Ctrl+Shift+Command+E" {
		t.Errorf("status = %q", got)
	}
	app.Press("toggle-key")
	app.Press(`role:option "B"`)
	if chord.Get().Key != "KeyB" {
		t.Errorf("key = %q", chord.Get().Key)
	}
	app.Press("toggle-clear")
	if !chord.Get().IsZero() || app.Find("toggle-status").Text != "未设置" {
		t.Errorf("after clear: %+v, %q", chord.Get(), app.Find("toggle-status").Text)
	}
}
