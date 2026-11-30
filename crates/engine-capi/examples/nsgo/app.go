// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	msimeengine "msime/engine-go"
)

// keys are the key bindings the window sends to the engine: NSGo hands an app the keys of its keymap, so every key the input box takes is bound, letters and the US layout's punctuation with and without Shift. No text field has the keyboard focus, so the system's own input method never sees them.
var keys = func() []string {
	out := []string{"space", "enter", "escape", "backspace", "pageup", "pagedown"}
	for _, c := range "abcdefghijklmnopqrstuvwxyz0123456789`-=[]\\;',./" {
		out = append(out, string(c), "shift+"+string(c))
	}
	return out
}()

// App is the window: the committed text with the preedit inline, the candidate row, and the scheme switch, driven by eng, which it starts.
func App(cx *core.Scope, eng *Engine) core.Node {
	colors := ui.ColorsOf(cx)
	phase := core.NewSignal(cx, Loading)
	problem := core.NewSignal(cx, "")
	version := core.NewSignal(cx, "")
	scheme := core.NewSignal(cx, msimeengine.SchemeQuanpin)
	preedit := core.NewSignal(cx, "")
	revision := core.NewSignal(cx, uint64(0))
	candidates := core.NewSignalFunc(cx, []Candidate(nil), slices.Equal)
	hasPrevious := core.NewSignal(cx, false)
	hasNext := core.NewSignal(cx, false)
	text := core.NewSignal(cx, "")

	eng.Start(func(s Snapshot) {
		cx.Post(func() {
			if s.Erase {
				text.Update(func(t string) string {
					_, size := utf8.DecodeLastRuneInString(t)
					return t[:len(t)-size]
				})
			}
			text.Update(func(t string) string { return t + s.Commit })
			phase.Set(s.Phase)
			problem.Set(s.Problem)
			version.Set(s.Version)
			scheme.Set(s.Scheme)
			preedit.Set(s.Preedit)
			revision.Set(s.Revision)
			candidates.Set(s.Candidates)
			hasPrevious.Set(s.HasPrevious)
			hasNext.Set(s.HasNext)
		})
	})
	for _, key := range keys {
		cx.OnKeyWith(key, core.KeyOptions{Repeat: true}, func() { eng.Key(key) })
	}

	schemeButton := func(label, id string, value msimeengine.Scheme) core.Node {
		return ui.ToggleButton{Text: label, TestID: id, On: func() bool { return scheme.Get() == value },
			OnChange: func(on bool) {
				if on {
					eng.SwitchScheme(value)
				}
			}}
	}
	header := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Height: core.Pt(ui.ButtonHeight)}, Children: []core.Node{
		ui.Text("msime engine", 15, ui.Semibold, colors.Text),
		core.Text{ContentFunc: version.Get, TestID: "version", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		ui.Spacer{},
		core.Show{When: func() bool { return phase.Get() == Ready }, Then: func(*core.Scope) core.Node {
			return ui.ToggleGroup{Label: "Scheme", Children: []core.Node{
				schemeButton("全拼", "scheme-quanpin", msimeengine.SchemeQuanpin),
				schemeButton("双拼", "scheme-shuangpin", msimeengine.SchemeShuangpin),
			}}
		}},
	}}

	// The text area: what was committed, then the preedit underlined in the accent, as an input box shows a composition.
	textArea := core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1}, StyleFunc: func() core.Style { return ui.CardStyle(cx) }, Children: []core.Node{
		core.Scroll{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
			core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{
				core.Show{
					When: func() bool { return text.Get() == "" && preedit.Get() == "" },
					Then: func(*core.Scope) core.Node {
						return core.Text{Content: "Type pinyin", TestID: "placeholder", Style: core.Style{FontSize: 18, LineHeight: 28}, StyleFunc: ui.Colored(colors.Faint)}
					},
					Else: func(*core.Scope) core.Node {
						return core.Text{TestID: "composition", Style: core.Style{FontSize: 18, LineHeight: 28}, StyleFunc: ui.Colored(colors.Text), Spans: []core.Span{
							{ContentFunc: text.Get},
							{ContentFunc: preedit.Get, StyleFunc: func() core.Style {
								return core.Style{Color: colors.Accent(), TextDecoration: core.TextDecorationUnderline}
							}},
						}}
					},
				},
			}},
		}},
	}}

	candidate := func(cx *core.Scope, item func() Candidate, _ func() int) core.Node {
		// Pages start at multiples of pageSize, so a row keyed by its index always sits at the same place on its page.
		place := item().Index%pageSize + 1
		first := place == 1
		return core.View{TestID: fmt.Sprintf("candidate-%d", place), Role: core.RoleButton, LabelFunc: func() string { return item().Word },
			OnPress: func(core.PressEvent) { eng.Select(revision.GetUntracked(), item().Index) },
			Style:   core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, Gap: 4, Padding: core.Symmetric(4, 10), CornerRadius: ui.RadiusControl},
			StyleFunc: func() core.Style {
				if first {
					return core.Style{Background: ui.TintsOf(cx).Accent()}
				}
				return core.Style{GroupStyle: &core.GroupStyle{Hover: &core.Style{Background: colors.Hover()}, Active: &core.Style{Background: colors.Pressed()}}}
			},
			Children: []core.Node{
				core.Text{Content: fmt.Sprint(place), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
				core.Text{ContentFunc: func() string { return item().Word }, TestID: fmt.Sprintf("word-%d", place), Style: core.Style{FontSize: 17, LineHeight: 24},
					StyleFunc: ui.Colored(colors.Text)},
			}}
	}
	pageButton := func(label, id string, icon func() *core.SVG, enabled func() bool, next bool) core.Node {
		return ui.Button{Icon: icon, Label: label, TestID: id, Variant: ui.ButtonGhost, Disabled: func() bool { return !enabled() },
			OnPress: func() { eng.Page(next) }}
	}
	candidateRow := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 2, Height: core.Pt(48), Padding: core.Symmetric(0, 6)},
		StyleFunc: func() core.Style { return ui.CardStyle(cx) }, Children: []core.Node{
			core.Each(candidates.Get, func(c Candidate) uint32 { return c.Index }, candidate),
			ui.Spacer{},
			core.Show{When: func() bool { return hasPrevious.Get() || hasNext.Get() }, Then: func(*core.Scope) core.Node {
				return core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{
					pageButton("Previous page", "page-previous", lucide.ChevronLeft, hasPrevious.Get, false),
					pageButton("Next page", "page-next", lucide.ChevronRight, hasNext.Get, true),
				}}
			}},
		}}

	editor := func(*core.Scope) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, Gap: 8}, Children: []core.Node{
			textArea,
			candidateRow,
			core.Text{ContentFunc: problem.Get, TestID: "problem", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Danger), MaxLines: 2},
		}}
	}
	failure := func(*core.Scope) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, Gap: 8, Padding: core.All(20)}, StyleFunc: func() core.Style { return ui.CardStyle(cx) }, Children: []core.Node{
			ui.Text("The engine could not start", 15, ui.Semibold, colors.Danger),
			core.Text{ContentFunc: problem.Get, TestID: "problem", Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Text), Selectable: core.SelectableOn},
			core.Text{Content: "run.sh builds the fixture dictionary and sets MSIME_ENGINE_LIB and MSIME_ENGINE_RESOURCES.", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		}}
	}
	loading := func(*core.Scope) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{
			ui.Spinner{Label: "Loading the engine", TestID: "loading"},
		}}
	}

	return core.View{
		Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Padding: core.All(16), Gap: 12},
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Background(), Color: colors.Text()}
		},
		Children: []core.Node{
			header,
			core.Show{When: func() bool { return phase.Get() == Ready }, Then: editor, Else: func(*core.Scope) core.Node {
				return core.Show{When: func() bool { return phase.Get() == Failed }, Then: failure, Else: loading}
			}},
		},
	}
}
