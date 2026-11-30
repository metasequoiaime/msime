// Package expression is the 标点与翻译 settings page (route settings:expression): how typed text comes out, the punctuation, the glosses and translations after the candidates, and the translation services with their credentials (pages/expression-page.tsx, expression-tabs.ts, punctuation-section.tsx, the candidate translation and translation provider sections, use-translation-settings.ts). Desktops also get the embedded offline translation model of the native translation windows (LocalTranslationSettings.h).
//
// The sentence association level and next-word rows of the React page belong to HarmonyOS phones only, which NSGo does not target; the desktop sentence models are on the 输入 page's 候选与联想 tab. iOS keeps its English suggestions switch in its app group defaults, out of reach of the shared preferences, so its own page keeps it.
package expression

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/ai/providers"
	"msime/settings-nsgo/internal/pages/expression/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
)

// ID is the page's route id.
const ID = "expression"

// The tabs of the desktop page.
const (
	TabPunctuation = "punctuation"
	TabGloss       = "gloss"
	TabProviders   = "providers"
)

// AIRoute is the AI 辅助 page the phones' notice opens.
const AIRoute = "settings:ai"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Languages, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// page is what the tabs read.
type page struct {
	cx       *core.Scope
	st       *prefs.Store
	caps     caps.Caps
	client   *rust.Client
	shell    platform.Shell
	env      hostenv.Env
	platform string
	mobile   bool
	host     Host
	linux    *providers.Linux
	// tencentChosen is the user choosing Tencent in this window, which shows its fields before any secret is set.
	tencentChosen *core.Signal[bool]
	packs         *packs
}

func newPage(cx *core.Scope) *page {
	c := caps.Use(cx)
	env := hostenv.Use(cx)
	p := &page{cx: cx, st: prefs.Use(cx), caps: c, client: rust.Use(cx), shell: platform.Use(cx), env: env, platform: c.Platform, mobile: c.Mobile,
		tencentChosen: core.NewSignal(cx, false)}
	if p.platform == "" {
		p.platform, p.mobile = env.Platform, env.Mobile
	}
	p.host = Host{MacOS: p.macos(), Windows: p.windows(), Linux: p.linuxHost(), AIGeneration: c.Bool("ai_generation", true)}
	p.linux = providers.NewLinux(cx)
	p.packs = newPacks(cx, p)
	return p
}

func (p *page) macos() bool     { return p.platform == hostenv.PlatformMacOS }
func (p *page) windows() bool   { return p.platform == hostenv.PlatformWindows }
func (p *page) linuxHost() bool { return p.platform == hostenv.PlatformLinux }
func (p *page) android() bool   { return p.platform == hostenv.PlatformAndroid }
func (p *page) ios() bool       { return p.platform == hostenv.PlatformIOS }
func (p *page) desktop() bool   { return p.macos() || p.windows() || p.linuxHost() }

// busy greys the controls until the document is loaded and while a conflict waits for an answer.
func (p *page) busy() bool { return p.st.State() != prefs.Ready }

func (p *page) tr() Translation    { return TranslationOf(p.st.Get) }
func (p *page) punct() Punctuation { return PunctuationOf(p.st.Get) }

func (p *page) set(path string) func(bool) { return func(v bool) { p.st.Set(path, v) } }
func (p *page) boolAt(path string, def bool) func() bool {
	return prefs.Bool(p.st, path, def)
}

// englishGloss reports whether the host draws the offline English glosses (every host but HarmonyOS, which NSGo does not target).
func (p *page) englishGloss() bool { return true }

// glossLanguages reports whether a gloss source is on, tracked.
func (p *page) glossLanguages() bool { return p.tr().GlossLanguagesEnabled(p.englishGloss()) }

// service is the translation service shown, tracked.
func (p *page) service() string { return p.tr().Service(p.host, p.tencentChosen.Get()) }

// setService selects service, as setTranslationProvider writes it.
func (p *page) setService(service string) {
	p.tencentChosen.Set(service == ServiceTencent)
	_, local := core.Untracked(p.cx, func() any { return p.st.Get("local_translation") }).(map[string]any)
	p.st.SetMany(ServicePatch(service, local))
}

// providersShown reports whether the host offers the translation services: Android's keyboard asks the account alone, from its switch in the translation group.
func (p *page) providersShown() bool { return !p.android() }

// New builds the page: on desktop the 标点设置, 候选释义 and 翻译服务 tabs; on phones the same groups one after another, as the React page shows them without tabs.
func New(cx *core.Scope) core.Node {
	p := newPage(cx)
	if p.st == nil {
		return core.View{}
	}
	if p.mobile {
		groups := []core.Node{p.punctuationTab(cx), p.glossTab(cx)}
		if p.providersShown() {
			groups = append(groups, p.providersTab(cx))
		}
		if p.host.AIGeneration {
			groups = append(groups, p.aiNotice(cx))
		}
		return core.View{TestID: "expression", Style: core.Style{Gap: 20}, Children: groups}
	}
	options := []ui.Option[string]{
		{Value: TabPunctuation, Label: locales.TabPunctuation(cx), TestID: "tab-" + TabPunctuation},
		{Value: TabGloss, Label: locales.TabGloss(cx), TestID: "tab-" + TabGloss},
	}
	panels := []core.Node{}
	selected := core.NewSignal(cx, TabPunctuation)
	panels = append(panels, panel(selected.Get, TabPunctuation, p.punctuationTab(cx)), panel(selected.Get, TabGloss, p.glossTab(cx)))
	if p.providersShown() {
		options = append(options, ui.Option[string]{Value: TabProviders, Label: locales.TabProviders(cx), TestID: "tab-" + TabProviders})
		panels = append(panels, panel(selected.Get, TabProviders, p.providersTab(cx)))
	}
	return core.View{TestID: "expression", Style: core.Style{Gap: 16}, Children: append([]core.Node{
		ui.Tabs[string]{Options: options, Value: selected.Get, OnChange: selected.Set, Label: locales.Title(cx)},
	}, panels...)}
}

// panel shows content while tab is selected and keeps it mounted while another is, as the React tabs keep their drafts.
func panel(selected func() string, tab string, content core.Node) core.Node {
	return core.View{TestID: "expression-" + tab, Style: core.Style{Gap: 20}, Children: []core.Node{content},
		StyleFunc: func() core.Style {
			if selected() == tab {
				return core.Style{}
			}
			return core.Style{Display: core.DisplayNone}
		}}
}

// tab lays out a tab's groups, nil ones left out.
func tab(id string, groups ...core.Node) core.Node {
	var children []core.Node
	for _, g := range groups {
		if g != nil {
			children = append(children, g)
		}
	}
	return core.View{TestID: "tab-content-" + id, Style: core.Style{Gap: 20}, Children: children}
}

// more is the 更多选项 disclosure, closed at first unless open says otherwise.
func more(cx *core.Scope, id string, open bool, rows ...core.Node) core.Node {
	state := core.NewSignal(cx, open)
	return core.View{Style: core.Style{Padding: core.Symmetric(4, 8)}, Children: []core.Node{ui.Collapsible{
		Text: locales.MoreOptions(cx), Open: state.Get, OnOpenChange: state.Set, TestID: id,
		Content: core.View{Children: rows},
	}}}
}

// line is an always visible line under the row before it: a warning, a status or a host limit.
func line(cx *core.Scope, text func() string, warn bool, id string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Show{When: func() bool { return text() != "" }, Then: func(cx *core.Scope) core.Node {
		color := colors.Muted
		if warn {
			color = colors.Warn
		}
		t := ui.Textf(text, 11.5, ui.Regular, color)
		t.Style.LineHeight = 16
		t.TestID = id
		return core.View{Style: core.Style{Padding: core.Edges{Left: 12, Right: 12, Top: 2, Bottom: 6}}, Children: []core.Node{t}}
	}}
}

// languageName names a target language.
func languageName(cx *core.Scope, code string) string {
	switch code {
	case "en":
		return locales.LangEn(cx)
	case "fr":
		return locales.LangFr(cx)
	case "ja":
		return locales.LangJa(cx)
	case "es":
		return locales.LangEs(cx)
	case "ru":
		return locales.LangRu(cx)
	case "de":
		return locales.LangDe(cx)
	case "ko":
		return locales.LangKo(cx)
	}
	return code
}
