// Package habits is the typing-habit tabs of the 输入 page: 中英模式 (default mode, mode scope, mode hints, app exceptions, Vim mode apps), 选词与翻页 (word to character, second and third candidate keys, paging keys), 候选与联想 (cloud candidates, mixed input, sentence association and learning), 输出设置 (Chinese output form and spacing) and 高级选项 (quick modes, fuzzy pinyin, autocorrection and frequency). It ports the groups packages/ui/src/settings/input-shared-settings-section.tsx renders for the input page, with the page's own additions from pages/input-page.tsx, and writes the shared preferences document through prefs.
//
// Two parts of those tabs stay elsewhere: the helpcode group of 高级选项 is the scheme work package's (it shares the helpcode tables and their import with the helpcode page), and iOS keeps its English suggestions switch in its app group defaults (MobileKeyboardFeedback), out of reach of the shared preferences, so the iOS app's own page keeps it.
package habits

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/input"
	"msime/settings-nsgo/internal/pages/input/habits/locales"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
)

// The tab ids and their places after the scheme tab, in the order of packages/ui/src/settings/input-tabs.ts.
const (
	TabMode       = "mode"
	TabSelection  = "selection"
	TabCandidates = "candidates"
	TabOutput     = "output"
	TabAdvanced   = "advanced"
)

func init() {
	visible := func(cx *core.Scope) bool { return prefs.Use(cx) != nil }
	input.RegisterTab(TabMode, 20, locales.TabMode, Mode, visible)
	input.RegisterTab(TabSelection, 30, locales.TabSelection, Selection, visible)
	input.RegisterTab(TabCandidates, 40, locales.TabCandidates, Candidates, visible)
	input.RegisterTab(TabOutput, 50, locales.TabOutput, Output, visible)
	input.RegisterTab(TabAdvanced, 60, locales.TabAdvanced, Advanced, visible)
}

// page is what every tab reads: the preferences, the host's capabilities and the core.
type page struct {
	cx       *core.Scope
	st       *prefs.Store
	caps     caps.Caps
	client   *rust.Client
	platform string
	mobile   bool
	edition  edition
}

// edition is the members of HostCapabilities.edition the tabs read; a host that reports no edition offers everything, as the React page reads a missing edition.
type edition struct {
	known             bool
	ID                string   `json:"id"`
	TemporaryJapanese *bool    `json:"temporary_japanese"`
	NeuralKeyboard    *bool    `json:"neural_keyboard"`
	InputSchemes      []string `json:"input_schemes"`
}

func newPage(cx *core.Scope) *page {
	c := caps.Use(cx)
	p := &page{cx: cx, st: prefs.Use(cx), caps: c, client: rust.Use(cx), platform: c.Platform, mobile: c.Mobile}
	if p.platform == "" {
		env := hostenv.Use(cx)
		p.platform, p.mobile = env.Platform, env.Mobile
	}
	if raw, ok := c.Host["edition"]; ok && json.Unmarshal(raw, &p.edition) == nil && string(raw) != "null" {
		p.edition.known = true
	}
	return p
}

func (p *page) macos() bool   { return p.platform == hostenv.PlatformMacOS }
func (p *page) windows() bool { return p.platform == hostenv.PlatformWindows }
func (p *page) linux() bool   { return p.platform == hostenv.PlatformLinux }
func (p *page) ios() bool     { return p.platform == hostenv.PlatformIOS }

// temporaryJapanese reports whether this edition carries temporary Japanese (host-api keeps it and Japanese mixed input off where it does not).
func (p *page) temporaryJapanese() bool {
	return p.edition.TemporaryJapanese == nil || *p.edition.TemporaryJapanese
}

// neuralKeyboard reports whether this edition carries the per-key rerank model.
func (p *page) neuralKeyboard() bool {
	return p.edition.NeuralKeyboard == nil || *p.edition.NeuralKeyboard
}

// offersScheme reports whether this edition offers scheme; a host without an edition offers every scheme.
func (p *page) offersScheme(scheme string) bool {
	if !p.edition.known || p.edition.InputSchemes == nil {
		return true
	}
	for _, s := range p.edition.InputSchemes {
		if s == scheme {
			return true
		}
	}
	return false
}

// busy greys every control until the document is loaded, and while a conflict waits for the user's answer.
func (p *page) busy() bool { return p.st.State() != prefs.Ready }

func (p *page) boolAt(path string, def bool) func() bool { return prefs.Bool(p.st, path, def) }
func (p *page) stringAt(path, def string) func() string {
	return prefs.String(p.st, path, def)
}
func (p *page) set(path string) func(bool) { return func(v bool) { p.st.Set(path, v) } }

// object returns a copy of the object at path, nil members dropped, so a change never touches the document the store holds; def fills the members the document lacks, as the React page reads a missing object as its defaults.
func (p *page) object(path string, def map[string]any) map[string]any {
	return objectOf(p.st.Get(path), def)
}

// objectGetter follows the object at path, tracked.
func (p *page) objectGetter(path string, def map[string]any) func() map[string]any {
	return func() map[string]any { return p.object(path, def) }
}

// patch writes the object at path changed by edit, whole: one save carries every member a single choice changes.
func (p *page) patch(path string, def map[string]any, edit func(m map[string]any)) {
	m := core.Untracked(p.cx, func() map[string]any { return p.object(path, def) })
	edit(m)
	p.st.Set(path, m)
}

// objectOf copies v when it is an object, over def.
func objectOf(v any, def map[string]any) map[string]any {
	out := make(map[string]any, len(def)+8)
	for k, d := range def {
		out[k] = d
	}
	if m, ok := v.(map[string]any); ok {
		for k, x := range m {
			if x != nil {
				out[k] = x
			}
		}
	}
	return out
}

// boolOf is m[key] when it is a boolean, else def.
func boolOf(m map[string]any, key string, def bool) bool {
	if b, ok := m[key].(bool); ok {
		return b
	}
	return def
}

// stringOf is m[key] when it is a string, else def.
func stringOf(m map[string]any, key, def string) string {
	if s, ok := m[key].(string); ok {
		return s
	}
	return def
}

// intOf is v when it is a whole number, else def.
func intOf(v any, def int) int {
	switch n := v.(type) {
	case json.Number:
		if i, err := strconv.ParseInt(string(n), 10, 64); err == nil {
			return int(i)
		}
		if f, err := n.Float64(); err == nil && f == math.Trunc(f) {
			return int(f)
		}
	case float64:
		if n == math.Trunc(n) {
			return int(n)
		}
	case int:
		return n
	}
	return def
}

// num is n as the store keeps numbers.
func num(n int) json.Number { return json.Number(strconv.Itoa(n)) }

// stringsOf is v when it is an array of strings (the others skipped), else nil.
func stringsOf(v any) []string {
	switch a := v.(type) {
	case []any:
		out := make([]string, 0, len(a))
		for _, x := range a {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return append([]string(nil), a...)
	}
	return nil
}

// anyStrings is ss as a JSON array the store keeps.
func anyStrings(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

// sortedKeys are m's keys in order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// options builds a select's options from value and label pairs.
func options(pairs ...string) []ui.Option[string] {
	out := make([]ui.Option[string], 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, ui.Option[string]{Value: pairs[i], Label: pairs[i+1]})
	}
	return out
}

// numberOptions are the options 1..n as text.
func numberOptions(values ...int) []ui.Option[string] {
	out := make([]ui.Option[string], len(values))
	for i, v := range values {
		s := strconv.Itoa(v)
		out[i] = ui.Option[string]{Value: s, Label: s}
	}
	return out
}

// tab lays out a tab's groups.
func tab(id string, groups ...core.Node) core.Node {
	var children []core.Node
	for _, g := range groups {
		if g != nil {
			children = append(children, g)
		}
	}
	return core.View{TestID: "habits-" + id, Style: core.Style{Gap: 20}, Children: children}
}

// more is the 更多选项 disclosure that holds the rows few people change, closed at first.
func more(cx *core.Scope, id string, rows ...core.Node) core.Node {
	open := core.NewSignal(cx, false)
	return core.View{Style: core.Style{Padding: core.Symmetric(4, 8)}, Children: []core.Node{ui.Collapsible{
		Text: locales.MoreOptions(cx), Open: open.Get, OnOpenChange: open.Set, TestID: id,
		Content: core.View{Children: rows},
	}}}
}

// sortStrings sorts identifiers so two openings of a list show the same order.
func sortStrings(s []string) { sort.Strings(s) }
