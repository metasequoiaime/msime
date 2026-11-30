// Package help is the 帮助 settings page (route settings:help), reached from the 帮助 row of 帮助与反馈 (on desktops a tab of 关于), as packages/ui/src/settings/help-settings-page.tsx draws it: on macOS and Linux three term-and-answer cards (开始输入, 候选词释义, 遇到问题) whose keys and fixes are the platform's own, Linux adding 联网与凭据, and the official site; on Windows and the phones the general guide (platform-copy.ts) with the phone's system keyboard settings.
package help

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/pages/help/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the page's route id.
const ID = "help"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.MessageCircleQuestionMark, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// Term is one row of a help card: a key or a question, and its answer.
type Term struct{ Term, Text string }

// Card is one titled card of terms.
type Card struct {
	Title string
	Terms []Term
}

// MacOSCards are the macOS cards: how to type, why English sits beside the candidates, and why the input method is not in the menu.
func MacOSCards(cx *core.Scope) []Card {
	return []Card{
		{locales.StartGroup(cx), []Term{
			{locales.TermShift(cx), locales.MacShift(cx)},
			{locales.TermDigits(cx), locales.Digits(cx)},
			{locales.TermPaging(cx), locales.Paging(cx)},
			{locales.TermFullWidth(cx), locales.MacFullWidth(cx)},
		}},
		{locales.GlossGroup(cx), []Term{
			{locales.TermOffline(cx), locales.Offline(cx)},
			{locales.TermOnline(cx), locales.MacOnline(cx)},
			{locales.TermTwoLanguages(cx), locales.TwoLanguages(cx)},
			{locales.TermTab(cx), locales.Tab(cx)},
			{locales.TermGlossDigits(cx), locales.GlossDigits(cx)},
		}},
		{locales.TroubleGroup(cx), []Term{
			{locales.TermNotInMenu(cx), locales.MacNotInMenu(cx)},
			{locales.TermNoGloss(cx), locales.NoGloss(cx)},
			{locales.TermNoUpdate(cx), locales.MacNoUpdate(cx)},
		}},
	}
}

// LinuxCards are the Linux cards in the macOS layout, with the keys and fixes that hold on Linux: both hosts handle the traditional and punctuation chords, the input method list differs between Fcitx5 and IBus, and the restart chord restarts IBus but only resets the MSIME addon under Fcitx5. Names and commands are this edition's; the traditional and punctuation rows are only for editions with a Chinese scheme.
func LinuxCards(cx *core.Scope, edition appinfo.Edition) []Card {
	names := appinfo.LinuxNamesOf(edition)
	chinese := len(edition.InputSchemes) == 0
	for _, scheme := range edition.InputSchemes {
		chinese = chinese || appinfo.IsChineseScheme(scheme)
	}
	start := []Term{
		{locales.TermShift(cx), locales.LinuxShift(cx)},
		{locales.TermDigits(cx), locales.Digits(cx)},
		{locales.TermPaging(cx), locales.Paging(cx)},
	}
	if chinese {
		start = append(start, Term{locales.TermTraditional(cx), locales.Traditional(cx)}, Term{locales.TermPunctuation(cx), locales.Punctuation(cx)})
	}
	return []Card{
		{locales.StartGroup(cx), start},
		{locales.GlossGroup(cx), []Term{
			{locales.TermOffline(cx), locales.Offline(cx)},
			{locales.TermOnline(cx), locales.LinuxOnline(cx)},
		}},
		{locales.TroubleGroup(cx), []Term{
			{locales.TermNotInList(cx), locales.LinuxNotInList(cx, names.Fcitx5Label, names.IBusLabel, names.SetupCommand)},
			{locales.TermNoResponse(cx), locales.LinuxNoResponse(cx)},
			{locales.TermNoTray(cx), locales.LinuxNoTray(cx, names.Name)},
			{locales.TermNoUpdate(cx), locales.LinuxNoUpdate(cx, names.SetupCommand)},
		}},
	}
}

// New builds the page for the host it runs in.
func New(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	problem := core.NewSignal(cx, "")
	var groups []core.Node
	switch c.Platform {
	case hostenv.PlatformMacOS:
		groups = cards(cx, MacOSCards(cx))
	case hostenv.PlatformLinux:
		groups = cards(cx, LinuxCards(cx, appinfo.EditionOf(c)))
		groups = append(groups, row.Group{Title: locales.NetworkGroup(cx), TestID: "network", Rows: []core.Node{paragraph(cx, locales.NetworkLinux(cx))}})
	default:
		return general(cx, c, problem)
	}
	if c.Can(platform.CanOpenURL) {
		groups = append(groups, row.Group{TestID: "more", Rows: []core.Node{
			row.Row{Title: locales.More(cx), Help: []string{locales.MoreHelp(cx)}, Problem: problem.Get, TestID: "documentation",
				Control: ui.Button{Text: locales.OpenSite(cx), Variant: ui.ButtonSecondary, TestID: "documentation-button",
					OnPress: func() { openDocumentation(cx, problem) }}},
		}})
	}
	return core.View{TestID: "help", Style: core.Style{Gap: 20}, Children: groups}
}

// general is the help of Windows and the phones: an introduction, how to start, the phone's permission note, the basics and the documentation.
func general(cx *core.Scope, c caps.Caps, problem *core.Signal[string]) core.Node {
	shell := platform.Use(cx)
	var intro, quick, network string
	switch c.Platform {
	case hostenv.PlatformAndroid:
		intro, quick, network = locales.IntroAndroid(cx), locales.QuickAndroid(cx), locales.NetworkAndroid(cx)
	case hostenv.PlatformIOS:
		intro, quick, network = locales.IntroIOS(cx), locales.QuickIOS(cx), locales.NetworkIOS(cx)
	default:
		intro, quick, network = locales.IntroWindows(cx), locales.QuickWindows(cx), locales.NetworkWindows(cx)
	}
	quickRows := []core.Node{paragraph(cx, quick)}
	if c.Mobile && c.Can(platform.CanCallNative) {
		label := locales.KeyboardAndroid(cx)
		if c.Platform == hostenv.PlatformIOS {
			label = locales.KeyboardIOS(cx)
		}
		keyboard := core.NewSignal(cx, "")
		quickRows = append(quickRows, row.Row{Title: label, Problem: keyboard.Get, TestID: "system-keyboard",
			Control: ui.Button{Text: locales.OpenKeyboard(cx), Variant: ui.ButtonSecondary, TestID: "system-keyboard-button", OnPress: func() {
				keyboard.Set("")
				rust.Do(cx, func(ctx context.Context) error {
					_, err := shell.CallNative(ctx, platform.NativeOpenIMESettings, nil)
					return err
				}, func(err error) {
					if err != nil {
						keyboard.Set(locales.OpenFailed(cx, err.Error()))
					}
				})
			}}})
	}
	groups := []core.Node{
		paragraphView(cx, intro, "intro"),
		row.Group{Title: locales.QuickStartGroup(cx), TestID: "quick-start", Rows: quickRows},
	}
	switch c.Platform {
	case hostenv.PlatformIOS:
		groups = append(groups, row.Group{Title: locales.FullAccessGroup(cx), TestID: "full-access", Rows: []core.Node{paragraph(cx, locales.FullAccess(cx))}})
	case hostenv.PlatformAndroid:
		groups = append(groups, row.Group{Title: locales.PermissionGroup(cx), TestID: "permission", Rows: []core.Node{paragraph(cx, locales.Permission(cx))}})
	}
	groups = append(groups, row.Group{Title: locales.BasicsGroup(cx), TestID: "basics", Rows: []core.Node{
		paragraph(cx, locales.Basics(cx)), paragraph(cx, network), paragraph(cx, locales.Explore(cx)),
	}})
	if c.Can(platform.CanOpenURL) {
		groups = append(groups, row.Group{Title: locales.MoreGroup(cx), TestID: "more", Rows: []core.Node{
			row.Row{Title: locales.FullDocs(cx), Problem: problem.Get, TestID: "documentation",
				Control: ui.Button{Text: locales.FullDocsButton(cx), Variant: ui.ButtonSecondary, TestID: "documentation-button",
					OnPress: func() { openDocumentation(cx, problem) }}},
		}})
	}
	return core.View{TestID: "help", Style: core.Style{Gap: 20}, Children: groups}
}

func openDocumentation(cx *core.Scope, problem *core.Signal[string]) {
	shell := platform.Use(cx)
	problem.Set("")
	rust.Do(cx, func(ctx context.Context) error { return shell.OpenURL(ctx, appinfo.DocumentationURL) }, func(err error) {
		if err != nil {
			problem.Set(locales.OpenFailed(cx, err.Error()))
		}
	})
}

// cards draws each card as a group of term rows, the first one set off from the rest when the card has more than one.
func cards(cx *core.Scope, list []Card) []core.Node {
	out := make([]core.Node, 0, len(list))
	for i, card := range list {
		rows := make([]core.Node, 0, len(card.Terms))
		for _, t := range card.Terms {
			rows = append(rows, termRow(cx, t))
		}
		out = append(out, row.Group{Title: card.Title, Rows: rows, TestID: "card-" + string(rune('a'+i))})
	}
	return out
}

// termRow is a key or question in a fixed column beside its answer.
func termRow(cx *core.Scope, t Term) core.Node {
	colors := ui.ColorsOf(cx)
	term := ui.Text(t.Term, 13, ui.Semibold, colors.Text)
	term.Style.Width = core.Pt(150)
	term.Style.FlexShrink = 0
	text := ui.Text(t.Text, 13, ui.Regular, colors.Muted)
	text.Style.FlexShrink = 1
	text.Style.LineHeight = 19
	return core.View{Style: core.Style{Direction: core.Row, Gap: 12, Padding: core.Symmetric(10, 12)}, Children: []core.Node{
		term, core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: []core.Node{text}},
	}}
}

// paragraph is a block of guide text inside a group.
func paragraph(cx *core.Scope, text string) core.Node {
	colors := ui.ColorsOf(cx)
	t := ui.Text(text, 13, ui.Regular, colors.Text)
	t.Style.LineHeight = 19
	return core.View{Style: core.Style{Padding: core.Symmetric(10, 12)}, Children: []core.Node{t}}
}

// paragraphView is a block of guide text above the groups.
func paragraphView(cx *core.Scope, text, id string) core.Node {
	colors := ui.ColorsOf(cx)
	t := ui.Text(text, 13, ui.Regular, colors.Muted)
	t.Style.LineHeight = 19
	t.TestID = id
	return core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{t}}
}
