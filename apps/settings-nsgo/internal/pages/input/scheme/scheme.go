// Package scheme is the 输入方案 tab of the 输入 page (route settings:input): the input language and Chinese scheme, each scheme's own options, the downloads a scheme needs, Wubi's options and code lookup, the macOS input menu entries, the helpcode settings, and on phones the touch keyboard schemes and nine-key shuangpin. It ports the scheme panel of packages/ui's input page (input-scheme-settings-content.tsx and the sections it composes), its custom shuangpin and nine-key shuangpin editors (shuangpin-custom-editor.tsx) and the helpcode group (pages/helpcode-page.tsx).
//
// The helpcode group sits at the end of this tab rather than in the 高级选项 tab the React page put it in: it is part of this package, and which family it shows follows the scheme chosen here.
package scheme

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/input"
	"msime/settings-nsgo/internal/pages/input/scheme/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
)

// TabID is the tab's id in the input page.
const TabID = "scheme"

func init() {
	input.RegisterTab(TabID, 0, locales.TabTitle, New, nil)
}

// The sub-views the tab can show instead of its groups.
const (
	viewGroups = ""
	viewLetter = "letter"
	viewNine   = "nine"
)

// tab is one shown scheme tab: what it reads and the state of its sub-views.
type tab struct {
	cx     *core.Scope
	st     *prefs.Store
	client *rust.Client
	caps   caps.Caps
	h      host
	env    hostenv.Env
	paths  hostenv.Paths
	shell  platform.Shell
	packs  *Packs
	view   *core.Signal[string]
	// legacyKeymap is the shuangpin key map switch the macOS input method kept in its own defaults, shown while the shared preferences have no shuangpin_keymap_hint, which is what the input method then follows.
	legacyKeymap *core.Signal[bool]
	wubiDraft    wubiDraft
}

// New builds the tab for the host it runs in. Without the shared preferences (outside the app shell) it shows nothing.
func New(cx *core.Scope) core.Node {
	st := prefs.Use(cx)
	if st == nil {
		return core.View{}
	}
	t := &tab{cx: cx, st: st, client: rust.Use(cx), caps: caps.Use(cx), env: hostenv.Use(cx), paths: hostenv.UsePaths(cx),
		shell: platform.Use(cx), view: core.NewSignal(cx, viewGroups)}
	t.h = hostOf(t.caps)
	editionID := ""
	if t.h.edition != nil {
		editionID = t.h.edition.ID
	}
	t.packs = NewPacks(cx, t.client, st, t.paths.PreferencesDirectory, editionID, t.env.HostOptions)
	t.legacyKeymap = core.NewSignal(cx, false)
	if t.caps.Platform == hostenv.PlatformMacOS && t.h.keymapHint && t.has(methodKeymapLegacy) {
		var on bool
		rust.Do(cx, func(ctx context.Context) error { return t.client.Call(ctx, methodKeymapLegacy, nil, &on) }, func(err error) {
			if err == nil {
				t.legacyKeymap.Set(on)
			}
		})
	}
	t.startWubiDraft(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		switch t.view.Get() {
		case viewLetter:
			if t.letterEditable() {
				return t.editor(cx, letterDefinition(cx))
			}
		case viewNine:
			if t.nineEditable() {
				return t.editor(cx, nineDefinition(cx))
			}
		}
		return t.groups(cx)
	})
}

// ---- reading the preferences ----

func (t *tab) str(path, def string) string {
	if v, ok := t.st.Get(path).(string); ok {
		return v
	}
	return def
}

func (t *tab) boolean(path string, def bool) bool {
	if v, ok := t.st.Get(path).(bool); ok {
		return v
	}
	return def
}

func (t *tab) scheme() string { return t.str("scheme", Quanpin) }

func (t *tab) lastChinese() string { return t.str("last_chinese_scheme", "") }

func (t *tab) notReady() bool { return t.st.State() != prefs.Ready }

// touchDoc reads what the touch keyboard rules need.
func (t *tab) touchDoc() touchDoc {
	d := touchDoc{scheme: t.scheme(), lastChinese: t.lastChinese(), shuangpinProfile: t.str("shuangpin_profile", "xiaohe"),
		layout: t.str("touch_keyboard_layout", "twenty_six_key")}
	if m, ok := t.st.Get("touch_keyboard_schemes").(map[string]any); ok {
		if list, ok := m["enabled"].([]any); ok {
			d.enabled = []string{}
			for _, v := range list {
				if s, ok := v.(string); ok {
					d.enabled = append(d.enabled, s)
				}
			}
		}
		d.selected, _ = m["selected"].(string)
	}
	return d
}

// handwritingScheme is what handwriting writes into scheme: the edition's default scheme.
func (t *tab) handwritingScheme() string {
	if t.h.edition != nil && t.h.edition.DefaultScheme != "" {
		return t.h.edition.DefaultScheme
	}
	return Quanpin
}

// ---- the methods the host offers ----

func (t *tab) has(method string) bool { return t.client != nil && t.client.Has(method) }

// letterEditable reports whether the host can check a custom shuangpin table and give the built-in ones, without which the page offers no custom shuangpin.
func (t *tab) letterEditable() bool {
	return t.has(methodValidateTable) && t.has(methodBuiltinTable)
}

func (t *tab) nineEditable() bool { return t.has(methodNineLayout) }

// ---- the tab's groups ----

func (t *tab) groups(cx *core.Scope) core.Node {
	nodes := []core.Node{t.schemeGroup(cx)}
	if t.caps.Mobile {
		nodes = append(nodes, core.Show{When: func() bool {
			return t.nineEditable() && inferredTouchScheme(t.touchDoc(), t.handwritingScheme()) == "nine_key_shuangpin"
		}, Then: t.nineKeyGroup})
	}
	nodes = append(nodes, core.Show{When: func() bool { return t.showWubi() && t.wubiLookupAvailable() }, Then: t.wubiLookupGroup})
	if t.showHelpcode() {
		nodes = append(nodes, t.helpcodeGroup(cx))
	}
	return core.View{TestID: "scheme-tab", Style: core.Style{Gap: 20}, Children: nodes}
}

// showWubi reports whether Wubi's options show: Wubi is the scheme, the edition has only Wubi, or a phone shows the Wubi keyboard.
func (t *tab) showWubi() bool {
	if t.caps.Mobile && t.touchHasWubi() {
		return true
	}
	return t.scheme() == Wubi || t.h.singleScheme() == Wubi
}

func (t *tab) touchHasWubi() bool {
	if !t.caps.Mobile {
		return false
	}
	for _, s := range t.touchDoc().enabledList() {
		if s == Wubi {
			return true
		}
	}
	return false
}

// showHelpcode is the React page's rule: desktops always, phones whose host takes Shift helpcodes, and only editions that have quanpin or shuangpin.
func (t *tab) showHelpcode() bool {
	return (!t.caps.Mobile || t.h.helpcodeShift) && t.h.usesHelpcode()
}

// joinKeys is a row list's identity: the group rebuilds only when it changes.
func joinKeys(keys []string) string { return strings.Join(keys, ",") }
