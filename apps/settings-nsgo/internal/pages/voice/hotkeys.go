package voice

import (
	"context"
	"encoding/json"
	"maps"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/shortcuts"
	"msime/settings-nsgo/internal/pages/voice/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/hotkey"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// noHold is 不使用 in the hold select.
const noHold = "none"

// hotkeyPlatform is the platform the voice hotkeys are described for (VoiceHotkeyPlatform).
func (p *page) hotkeyPlatform() string {
	switch {
	case p.macos, p.windows, p.linux:
		return p.platform
	}
	return "other"
}

// hotkeysGroup is 语音快捷键 (VoiceHotkeysSection): the three press-and-hold chords as one choice, since the host takes one at a time; the space lock while a chord is chosen, on hosts that read it; and Ctrl+F9 under 更多选项.
func (p *page) hotkeysGroup(cx *core.Scope, s shape) core.Node {
	if !p.showHotkeys() {
		return nil
	}
	plat := p.hotkeyPlatform()
	macos, other := plat == "macos", plat == "other"
	desktop := plat == "windows" || plat == "linux"
	title := locales.HoldDesktop(cx)
	switch {
	case macos:
		title = locales.HoldMacOS(cx)
	case other:
		title = locales.HoldOther(cx)
	}
	var opts []ui.Option[string]
	for _, h := range holdKeys {
		label := h.DesktopLabel
		switch {
		case macos:
			label = h.MacOSLabel
		case other:
			label = h.OtherLabel
		}
		opts = append(opts, ui.Option[string]{Value: h.Key, Label: label, TestID: "voice-hold-option-" + h.Key})
	}
	opts = append(opts, ui.Option[string]{Value: noHold, Label: locales.HoldNone(cx), TestID: "voice-hold-option-none"})
	rows := []core.Node{selectrow.Row[string]{Title: title, Options: opts, Disabled: p.busy, TestID: "voice-hold",
		Value: func() string {
			if k := p.selectedHoldKey(); k != "" {
				return k
			}
			return noHold
		},
		OnChange: func(v string) {
			if v == noHold {
				v = ""
			}
			p.set(holdKeyPatch(v))
		}}}
	if p.showSpaceLock() && s.hold {
		label := locales.SpaceLock(cx)
		if desktop {
			label = locales.SpaceLockDesktop(cx)
		}
		rows = append(rows, switchrow.Row{Title: label, Checked: func() bool { return p.flag("hotkey_hold_space_lock", true) },
			OnChange: p.setBool("hotkey_hold_space_lock"), Disabled: p.busy, TestID: "voice-space-lock"})
	}
	rows = append(rows, more{State: p.folded("hotkeys", func() bool { return false }), TestID: "voice-hotkeys-more", Rows: []core.Node{
		switchrow.Row{Title: locales.CtrlF9(cx), Checked: func() bool { return p.flag("hotkey_ctrl_f9", true) },
			OnChange: p.setBool("hotkey_ctrl_f9"), Disabled: p.busy, TestID: "voice-ctrl-f9"},
	}})
	var help string
	switch plat {
	case "linux":
		help = locales.HotkeysHelpLinux(cx)
	case "macos":
		help = locales.HotkeysHelpMacOS(cx)
	case "windows":
		help = locales.HotkeysHelpWindows(cx)
	default:
		help = locales.HotkeysHelpOther(cx)
	}
	return row.Group{Title: locales.HotkeysGroup(cx), Help: []string{help}, Rows: rows, TestID: "voice-hotkeys-group"}
}

// keybindings are the document's keybindings over client-core's defaults.
func (p *page) keybindings() map[string]any {
	out := make(map[string]any, len(shortcuts.DefaultKeybindings)+4)
	for k, v := range shortcuts.DefaultKeybindings {
		out[k] = v
	}
	if m, ok := p.st.Get("keybindings").(map[string]any); ok {
		for k, v := range m {
			if v != nil {
				out[k] = v
			}
		}
	}
	return out
}

// toggleGroup rebinds the voice toggle hotkey (keybindings.toggle_voice_input) on macOS and Linux, whose cores check a chord before it is written (ToggleHotkeysSection, voiceOnly): the chord is built with widgets/hotkey, checked by check_toggle_hotkey with the voice hotkeys' Ctrl+F9 in force, and written in its canonical form; a conflict names what holds the chord.
func (p *page) toggleGroup(cx *core.Scope) core.Node {
	if !(p.macos || p.linux) || !p.has(shortcuts.MethodCheckToggleHotkey) || !p.has(shortcuts.MethodToggleHotkeyChords) {
		return nil
	}
	const field = "toggle_voice_input"
	keysJSON := core.NewMemo(cx, func() string {
		b, _ := json.Marshal(p.keybindings())
		return string(b)
	})
	client := p.client
	decoded := core.NewResource(cx, func() (string, bool) { return keysJSON.Get(), true },
		func(ctx context.Context, keys string, _ core.ResourceInfo) (map[string]*hotkey.Chord, error) {
			var out map[string]*hotkey.Chord
			err := client.Call(ctx, shortcuts.MethodToggleHotkeyChords, map[string]json.RawMessage{"keybindings": json.RawMessage(keys)}, &out)
			return out, err
		})
	draft := core.NewSignalFunc[*hotkey.Chord](cx, nil, nil)
	problem := core.NewSignal(cx, "")
	value := func() hotkey.Chord {
		if d := draft.Get(); d != nil {
			return *d
		}
		if m, ok := decoded.Get(); ok && m["voice_input"] != nil {
			return *m["voice_input"]
		}
		return hotkey.Chord{}
	}
	commit := func(c hotkey.Chord) {
		draft.Set(&c)
		if !c.IsZero() && !c.Ctrl && !c.Alt && !c.Shift && !c.Meta && typingKey(c.Key) {
			problem.Set(locales.HotkeyNeedsModifier(cx))
			return
		}
		problem.Set("")
		request := map[string]any{"field": field, "chord": shortcuts.ChordText(c), "keybindings": core.Untracked(cx, p.keybindings),
			"voice_ctrl_f9": core.Untracked(cx, func() bool { return p.flag("hotkey_ctrl_f9", true) })}
		rust.Do(cx, func(ctx context.Context) error {
			var res struct {
				OK    bool   `json:"ok"`
				Chord string `json:"chord"`
				Kind  string `json:"kind"`
				Owner string `json:"owner"`
			}
			err := client.Call(ctx, shortcuts.MethodCheckToggleHotkey, request, &res)
			cx.Post(func() {
				if d := draft.GetUntracked(); d == nil || *d != c {
					return
				}
				switch {
				case err != nil:
					problem.Set(locales.HotkeyCheckFailed(cx))
				case res.OK:
					draft.Set(nil)
					kb := core.Untracked(cx, p.keybindings)
					kb[field] = res.Chord
					p.st.Set("keybindings", kb)
					// The row shows the chord at once: the keybindings are decoded again on a goroutine, and until that answers the row would show the old chord, which the next modifier or key the user picks would start from.
					next := map[string]*hotkey.Chord{}
					if m, ok := decoded.Get(); ok {
						maps.Copy(next, m)
					}
					next["voice_input"] = &c
					decoded.Mutate(next)
				case res.Kind == "conflict":
					problem.Set(locales.HotkeyConflict(cx, shortcuts.OwnerLabel(cx, res.Owner)))
				default:
					problem.Set(locales.HotkeyInvalid(cx))
				}
			})
			return nil
		}, nil)
	}
	return row.Group{Title: locales.ToggleGroup(cx), Help: []string{locales.ToggleHelp(cx)}, TestID: "voice-toggle-group", Rows: []core.Node{
		hotkey.Row{Title: locales.ToggleVoice(cx), Platform: p.platform, Value: value, OnChange: commit, Problem: problem.Get, Disabled: p.busy,
			TestID: "voice-toggle"},
	}}
}

// typingKey reports whether a chord without modifiers would take a key away from typing: anything but a function key.
func typingKey(key string) bool {
	return key != "" && !(len(key) >= 2 && key[0] == 'F' && key[1] >= '0' && key[1] <= '9')
}
