// Package hotkey edits a keyboard shortcut. NSGo has no shortcut recorder (no view hears raw key chords outside a text field), so the chord is built from modifier toggles and a key picked from client-core's KeyChord names, which also makes chords no physical keyboard can type easy to set.
package hotkey

import (
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/locales"
)

// Chord is a shortcut as client-core's KeyChord decodes it ({key, ctrl, alt, shift, meta}); Key is a canonical key name, "" for none.
type Chord struct {
	Key   string `json:"key"`
	Ctrl  bool   `json:"ctrl"`
	Alt   bool   `json:"alt"`
	Shift bool   `json:"shift"`
	Meta  bool   `json:"meta"`
}

// IsZero reports whether c binds nothing.
func (c Chord) IsZero() bool { return c.Key == "" }

// Keys are KeyChord's canonical key names, in the order the picker lists them (msime_client.h, the toggle hotkey decoder).
var Keys = func() []string {
	var keys []string
	for c := 'A'; c <= 'Z'; c++ {
		keys = append(keys, "Key"+string(c))
	}
	for c := '0'; c <= '9'; c++ {
		keys = append(keys, "Digit"+string(c))
	}
	for i := 1; i <= 12; i++ {
		keys = append(keys, "F"+strconv.Itoa(i))
	}
	return append(keys, "Space", "Semicolon", "Equal", "Comma", "Minus", "Period", "Slash", "Backquote", "BracketLeft", "Backslash", "BracketRight", "Quote")
}()

// keySymbols are what a key name shows as.
var keySymbols = map[string]string{
	"Space": "Space", "Semicolon": ";", "Equal": "=", "Comma": ",", "Minus": "-", "Period": ".", "Slash": "/",
	"Backquote": "`", "BracketLeft": "[", "Backslash": "\\", "BracketRight": "]", "Quote": "'",
}

// KeyLabel is how key shows: KeyA as A, Digit1 as 1, punctuation as its character.
func KeyLabel(key string) string {
	if s, ok := keySymbols[key]; ok {
		return s
	}
	if k, ok := strings.CutPrefix(key, "Key"); ok {
		return k
	}
	if d, ok := strings.CutPrefix(key, "Digit"); ok {
		return d
	}
	return key
}

// metaName is the label of the meta modifier on platform: Command on macOS, Win on Windows, Super on Linux.
func metaName(cx *core.Scope, platform string) string {
	switch platform {
	case hostenv.PlatformMacOS:
		return locales.HotkeyCommand(cx)
	case hostenv.PlatformWindows:
		return locales.HotkeyWin(cx)
	}
	return locales.HotkeySuper(cx)
}

// Format writes c as the user reads it, modifiers first ("Ctrl+Shift+A"), or "" for none.
func Format(cx *core.Scope, platform string, c Chord) string {
	if c.IsZero() {
		return ""
	}
	var parts []string
	if c.Ctrl {
		parts = append(parts, locales.HotkeyCtrl(cx))
	}
	if c.Alt {
		parts = append(parts, locales.HotkeyAlt(cx))
	}
	if c.Shift {
		parts = append(parts, locales.HotkeyShift(cx))
	}
	if c.Meta {
		parts = append(parts, metaName(cx, platform))
	}
	return strings.Join(append(parts, KeyLabel(c.Key)), "+")
}

// Row edits one shortcut. The current chord stays visible under the title.
type Row struct {
	Title    string
	Help     []string
	Platform string
	Value    func() Chord
	OnChange func(Chord)
	// Problem is a validation error from the preferences, such as a chord already taken.
	Problem  func() string
	Disabled func() bool
	TestID   string
}

func (r Row) id(part string) string {
	if r.TestID == "" {
		return ""
	}
	return r.TestID + "-" + part
}

// Render implements core.Node.
func (r Row) Render(cx *core.Scope) core.Node {
	change := func(edit func(*Chord)) {
		c := core.Untracked(cx, r.Value)
		edit(&c)
		if r.OnChange != nil {
			r.OnChange(c)
		}
	}
	modifier := func(label string, on func(Chord) bool, set func(*Chord, bool), id string) core.Node {
		return ui.ToggleButton{Text: label, On: func() bool { return on(r.Value()) }, TestID: r.id(id),
			OnChange: func(v bool) { change(func(c *Chord) { set(c, v) }) }}
	}
	options := make([]ui.Option[string], 0, len(Keys))
	for _, k := range Keys {
		options = append(options, ui.Option[string]{Value: k, Label: KeyLabel(k)})
	}
	controls := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Wrap: core.Wrap}, Children: []core.Node{
		modifier(locales.HotkeyCtrl(cx), func(c Chord) bool { return c.Ctrl }, func(c *Chord, v bool) { c.Ctrl = v }, "ctrl"),
		modifier(locales.HotkeyAlt(cx), func(c Chord) bool { return c.Alt }, func(c *Chord, v bool) { c.Alt = v }, "alt"),
		modifier(locales.HotkeyShift(cx), func(c Chord) bool { return c.Shift }, func(c *Chord, v bool) { c.Shift = v }, "shift"),
		modifier(metaName(cx, r.Platform), func(c Chord) bool { return c.Meta }, func(c *Chord, v bool) { c.Meta = v }, "meta"),
		ui.Select[string]{Options: options, Value: func() string { return r.Value().Key }, Placeholder: locales.HotkeyKey(cx),
			Label: locales.HotkeyKey(cx), Searchable: true, TestID: r.id("key"),
			OnChange: func(k string) { change(func(c *Chord) { c.Key = k }) }},
		ui.Button{Text: locales.HotkeyClear(cx), Variant: ui.ButtonGhost, Size: ui.SizeSmall, TestID: r.id("clear"),
			Disabled: func() bool { return r.Value().IsZero() },
			OnPress: func() {
				if r.OnChange != nil {
					r.OnChange(Chord{})
				}
			}},
	}}
	status := func() string {
		if s := Format(cx, r.Platform, r.Value()); s != "" {
			return s
		}
		return locales.HotkeyNone(cx)
	}
	return row.Row{Title: r.Title, Help: r.Help, Status: status, Problem: r.Problem, Disabled: r.Disabled, Stacked: true,
		TestID: r.TestID, Control: controls}
}
