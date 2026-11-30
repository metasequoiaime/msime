// Package screenkeyboard is the 屏幕键盘 settings page (route settings:screen-keyboard), as pages/screen-keyboard-page.tsx draws it outside HarmonyOS: the screen keyboard's picture in the global theme (dragged to change its spacing) and, on desktops, the button opening the keyboard panel; its size, its toolbar's voice entry and buttons, the touch layouts' switches, the nine-key swipe, and a way to the 主题 page for its appearance. Phones add what their own keyboard pages kept in the shared preferences: the key sound pack, the iPhone quick symbols, Android's text editing trackpad, the entries to the 按键布局 and iPad pages, and a way to the host's own keyboard page for what only that device stores (key sound and vibration switches, swipe and glide gestures, the floating keyboard).
//
// On desktops 手写输入 stays a page of its own in the sidebar rather than a tab of this one (the Tauri shell's 键盘与手写): the NSGo shell lists the handwriting page by itself.
package screenkeyboard

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/legacy"
	"msime/settings-nsgo/internal/pages/screenkeyboard/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/keyboardpreview"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/sliderrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
	"msime/settings-nsgo/internal/widgets/textrow"
)

// ID is the page's route id.
const ID = "screen-keyboard"

// Sub-page routes this page leads to on phones.
const (
	TabletRoute    = "settings:tablet"
	KeyLayoutRoute = "settings:key-layout-styles"
	SkinRoute      = "settings:skin"
)

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Keyboard, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// page is one showing of the page.
type page struct {
	c      caps.Caps
	st     *prefs.Store
	client *rust.Client
	shell  platform.Shell
	env    hostenv.Env
	paths  hostenv.Paths
	mobile bool
	// showHeight and showSpacing say whether the host's keyboard follows the stored height and spacing (HostCapabilities.touch_keyboard_height, touch_keyboard_spacing).
	showHeight, showSpacing bool
	themes                  *core.Signal[keyboardpreview.Themes]
}

// New builds the page for the host it runs in.
func New(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	p := &page{c: c, st: prefs.Use(cx), client: rust.Use(cx), shell: platform.Use(cx), env: hostenv.Use(cx), paths: hostenv.UsePaths(cx),
		mobile: c.Mobile, showHeight: c.Bool("touch_keyboard_height", true), showSpacing: c.Bool("touch_keyboard_spacing", true),
		themes: core.NewSignalFunc[keyboardpreview.Themes](cx, nil, nil)}
	p.loadThemes(cx)
	groups := []core.Node{p.keyboardGroup(cx)}
	if p.st != nil {
		if g := p.sizeGroup(cx); g != nil {
			groups = append(groups, g)
		}
		if g := p.toolbarGroup(cx); g != nil {
			groups = append(groups, g)
		}
		if g := p.layoutGroup(cx); g != nil {
			groups = append(groups, g)
		}
		if g := p.gestureGroup(cx); g != nil {
			groups = append(groups, g)
		}
		if p.mobile {
			groups = append(groups, p.feedbackGroup(cx))
		}
		if c.Platform == hostenv.PlatformIOS {
			groups = append(groups, p.quickSymbolsGroup(cx))
		}
		if c.Platform == hostenv.PlatformAndroid && p.client != nil && p.client.Has("text_trackpad_options") {
			groups = append(groups, p.trackpadGroup(cx))
		}
		groups = append(groups, p.appearanceGroup(cx))
	}
	if g := p.deviceGroup(cx); g != nil {
		groups = append(groups, g)
	}
	return core.View{TestID: "screen-keyboard", Style: core.Style{Gap: 20}, Children: groups}
}

func (p *page) notReady() bool { return p.st == nil || p.st.State() != prefs.Ready }

// call runs fn off the graph goroutine with cx's own context and reports its error, "" on success, to done on the graph goroutine.
func call(cx *core.Scope, fn func(ctx context.Context) error, done func(problem string)) {
	rust.Do(cx, fn, func(err error) {
		if err != nil {
			done(err.Error())
		} else {
			done("")
		}
	})
}

// loadThemes reads the theme catalog the picture is painted from; the picture shows the system keyboard until it comes.
func (p *page) loadThemes(cx *core.Scope) {
	if p.client == nil || !p.client.Has("theme_catalog") {
		return
	}
	var themes keyboardpreview.Themes
	rust.Do(cx, func(ctx context.Context) error {
		var err error
		themes, err = keyboardpreview.LoadThemes(ctx, p.client)
		return err
	}, func(err error) {
		if err == nil {
			p.themes.Set(themes)
		}
	})
}

// previewDark is the mode the picture draws in: the keyboard's own override where the host reads one, else the colour mode, else the system's (useCandidatePreviewTheme).
func (p *page) previewDark(cx *core.Scope) bool {
	if p.st != nil {
		if !p.c.Bool("surface_themes_follow", false) {
			switch prefs.String(p.st, KeyScreenTheme, "follow")() {
			case "dark":
				return true
			case "light":
				return false
			}
		}
		switch prefs.String(p.st, "theme", "system")() {
		case "dark":
			return true
		case "light":
			return false
		}
	}
	return cx.Env().Dark()
}

func (p *page) palette(cx *core.Scope) func() keyboardpreview.Palette {
	return func() keyboardpreview.Palette {
		global := keyboardpreview.ThemeSystem
		var custom map[string]any
		if p.st != nil {
			global = prefs.String(p.st, "global_theme", keyboardpreview.ThemeSystem)()
			custom, _ = p.st.Get("custom_theme").(map[string]any)
		}
		return p.themes.Get().Palette(global, custom, p.c.Platform, p.previewDark(cx))
	}
}

func (p *page) intPref(key string, def int64) func() int {
	if p.st == nil {
		return func() int { return int(def) }
	}
	v := prefs.Int(p.st, key, def)
	return func() int { return int(v()) }
}

// keyboardGroup is the picture and, where the desktop can open it, the screen keyboard panel. A host that draws its keyboard with the default height or spacing whatever is stored (macOS) shows the keyboard as it really is.
func (p *page) keyboardGroup(cx *core.Scope) core.Node {
	var rows []core.Node
	if !p.mobile && p.c.Can(platform.CanOpenPanel) {
		problem := core.NewSignal(cx, "")
		rows = append(rows, row.Row{Title: locales.OpenKeyboard(cx), Help: []string{locales.OpenKeyboardHelp(cx)}, Problem: problem.Get, TestID: "open-keyboard",
			Control: ui.Button{Text: locales.OpenKeyboardButton(cx), Variant: ui.ButtonSecondary, TestID: "open-keyboard-button",
				OnPress: func() {
					problem.Set("")
					call(cx, func(ctx context.Context) error { return p.shell.OpenPanel(ctx, PanelSurface) }, func(reason string) {
						if reason != "" {
							problem.Set(locales.OpenKeyboardFailed(cx, reason))
						}
					})
				}}})
	}
	key, rowSpacing, height := p.intPref(KeyKeySpacing, keyboardpreview.DefaultKeySpacing), p.intPref(KeyRowSpacing, keyboardpreview.DefaultRowSpacing),
		p.intPref(KeyHeight, keyboardpreview.DefaultHeight)
	if !p.showSpacing {
		key = func() int { return keyboardpreview.DefaultKeySpacing }
		rowSpacing = func() int { return keyboardpreview.DefaultRowSpacing }
	}
	if !p.showHeight {
		height = func() int { return keyboardpreview.DefaultHeight }
	}
	rowsOf := keyboardpreview.DesktopRows
	if p.mobile {
		rowsOf = keyboardpreview.TouchRows
	}
	preview := keyboardpreview.Skin{Rows: rowsOf, Touch: p.mobile, KeyTenths: key, RowTenths: rowSpacing, Height: height, Palette: p.palette(cx),
		MaxWidth: 640, TestID: "keyboard-preview"}
	if p.showSpacing && p.st != nil {
		preview.Drag = &keyboardpreview.Drag{Key: key, Row: rowSpacing, Disabled: p.notReady,
			OnCommit: func(k, r int) { p.st.SetMany(map[string]any{KeyKeySpacing: k, KeyRowSpacing: r}) }}
	}
	rows = append(rows, core.View{Style: core.Style{Padding: core.All(12)}, Children: []core.Node{preview}})
	return row.Group{Title: locales.GroupKeyboard(cx), Rows: rows, TestID: "keyboard-group"}
}

func (p *page) toolbarComponents() bool {
	return p.c.Bool("touch_toolbar_components", false)
}

// sizeGroup is the height, the two spacings and 恢复默认, which also resets the toolbar group below; a host that follows neither the height nor the spacing has none of it.
func (p *page) sizeGroup(cx *core.Scope) core.Node {
	if !p.showHeight && !p.showSpacing {
		return nil
	}
	help := []string{locales.SizeHelp(cx)}
	if p.showSpacing {
		help = append(help, locales.SizeHelpDrag(cx))
	}
	var rows []core.Node
	if p.showHeight {
		rows = append(rows, sliderrow.Row{Title: locales.Height(cx), TestID: "height", Min: keyboardpreview.HeightMin, Max: keyboardpreview.HeightMax, Step: 1,
			Value: prefs.Float(p.st, KeyHeight, keyboardpreview.DefaultHeight), Disabled: p.notReady,
			Format: func(v float64) string {
				n := int(v)
				s := strconv.Itoa(n)
				if n > 0 {
					s = "+" + s
				}
				return locales.Dp(cx, s)
			},
			OnCommit: func(v float64) { p.st.Set(KeyHeight, int(v)) }})
	}
	if p.showSpacing {
		tenths := func(v float64) string { return locales.Dp(cx, strconv.FormatFloat(v/10, 'f', 1, 64)) }
		rows = append(rows,
			sliderrow.Row{Title: locales.KeySpacing(cx), TestID: "key-spacing", Min: keyboardpreview.KeySpacingMin, Max: keyboardpreview.KeySpacingMax, Step: 1,
				Value: prefs.Float(p.st, KeyKeySpacing, keyboardpreview.DefaultKeySpacing), Disabled: p.notReady, Format: tenths,
				OnCommit: func(v float64) { p.st.Set(KeyKeySpacing, int(v)) }},
			sliderrow.Row{Title: locales.RowSpacing(cx), TestID: "row-spacing", Min: keyboardpreview.RowSpacingMin, Max: keyboardpreview.RowSpacingMax, Step: 1,
				Value: prefs.Float(p.st, KeyRowSpacing, keyboardpreview.DefaultRowSpacing), Disabled: p.notReady, Format: tenths,
				OnCommit: func(v float64) { p.st.Set(KeyRowSpacing, int(v)) }})
	}
	rows = append(rows, p.resetRow(cx))
	return row.Group{Title: locales.GroupSize(cx), Help: help, Rows: rows, TestID: "size-group"}
}

// subjects names what 恢复默认 resets here: only the rows this page shows.
func (p *page) subjects(cx *core.Scope) string {
	var s []string
	if p.showHeight {
		s = append(s, locales.SubjectHeight(cx))
	}
	if p.showSpacing {
		s = append(s, locales.SubjectSpacing(cx))
	}
	if voiceShown(p.c.Platform) {
		s = append(s, locales.SubjectVoice(cx))
	}
	if p.toolbarComponents() || p.c.Bool("touch_toolbar_tools", false) {
		s = append(s, locales.SubjectToolbar(cx))
	}
	return resetSubjects(s, locales.SubjectSeparator(cx), func(head, last string) string { return locales.SubjectJoin(cx, head, last) },
		locales.SubjectFallback(cx))
}

// resetRow asks before it puts the geometry, the voice entry and the toolbars back to client-core's defaults, which it reads from default_preferences rather than writing values of its own (the React page deleted the members).
func (p *page) resetRow(cx *core.Scope) core.Node {
	subjects := p.subjects(cx)
	open := core.NewSignal(cx, false)
	status := core.NewSignal(cx, "")
	problem := core.NewSignal(cx, "")
	reset := func() {
		problem.Set("")
		var defaults map[string]json.RawMessage
		call(cx, func(ctx context.Context) error { return p.client.Call(ctx, "default_preferences", nil, &defaults) }, func(reason string) {
			if reason != "" {
				problem.Set(locales.ResetFailed(cx, reason))
				return
			}
			patch := map[string]any{}
			for _, k := range ResetKeys {
				raw, ok := defaults[k]
				if !ok {
					continue
				}
				d := json.NewDecoder(strings.NewReader(string(raw)))
				d.UseNumber()
				var v any
				if d.Decode(&v) == nil {
					patch[k] = v
				}
			}
			p.st.SetMany(patch)
			status.Set(locales.ResetDone(cx))
		})
	}
	return core.Group{
		row.Row{Title: locales.Reset(cx), Help: []string{locales.ResetHelp(cx, subjects)}, Status: status.Get, Problem: problem.Get, TestID: "reset",
			Disabled: func() bool { return p.notReady() || p.client == nil || !p.client.Has("default_preferences") },
			Control: ui.Button{Text: locales.ResetButton(cx), Variant: ui.ButtonSecondary, TestID: "reset-button",
				OnPress: func() { open.Set(true) }}},
		ui.AlertDialog{Open: open.Get, OnOpenChange: func(o bool, _ base.Reason) { open.Set(o) }, TestID: "reset-dialog",
			Title: locales.ResetTitle(cx), Description: locales.ResetMessage(cx, subjects),
			Actions: []ui.AlertAction{
				{Text: locales.ResetCancel(cx), Variant: ui.ButtonSecondary, TestID: "reset-cancel"},
				{Text: locales.ResetConfirm(cx), Color: ui.ColorsOf(cx).Danger, TestID: "reset-confirm", OnPress: reset},
			}},
	}
}

// toolbarGroup is the voice entry and the toolbar's buttons, absent where the host has neither (TouchKeyboardToolbarSection).
func (p *page) toolbarGroup(cx *core.Scope) core.Node {
	voice := voiceShown(p.c.Platform)
	components := p.toolbarComponents()
	if !voice && !components {
		return nil
	}
	var rows []core.Node
	if voice {
		rows = append(rows, switchrow.Row{Title: locales.VoiceShortcut(cx), Help: []string{locales.VoiceShortcutHelp(cx)}, TestID: "voice-shortcut",
			Checked: prefs.Bool(p.st, KeyVoiceShortcut, false), Disabled: p.notReady, OnChange: func(v bool) { p.st.Set(KeyVoiceShortcut, v) }})
	}
	if components {
		labels := map[string]string{"layout": locales.ToolbarLayout(cx), "emoji": locales.ToolbarEmoji(cx), "skin": locales.ToolbarSkin(cx),
			"clipboard": locales.ToolbarClipboard(cx), "ai": locales.ToolbarAi(cx), "character_set": locales.ToolbarCharacterSet(cx),
			"fullwidth": locales.ToolbarFullwidth(cx), "punctuation": locales.ToolbarPunctuation(cx)}
		var checks []core.Node
		for _, b := range ToolbarButtons {
			key, def := b.Key, b.On
			checks = append(checks, ui.Checkbox{Text: labels[key], Label: locales.ToolbarItemLabel(cx, labels[key]), TestID: "toolbar-" + key,
				Disabled: p.notReady, Checked: prefs.Bool(p.st, KeyToolbar+"."+key, def),
				OnChange: func(v bool) { p.st.Set(KeyToolbar+"."+key, v) }})
		}
		rows = append(rows, row.Row{Title: locales.ToolbarButtons(cx), Help: []string{locales.ToolbarButtonsHelp(cx)}, Stacked: true, TestID: "toolbar-buttons",
			Control: core.View{Style: core.Style{Gap: 8}, Children: checks}})
	}
	return row.Group{Title: locales.GroupToolbar(cx), Rows: rows, TestID: "toolbar-group"}
}

// layoutGroup is the touch layouts' switches: the double pinyin key hints and the quanpin Shift on phones, the split keyboard and the large-screen side number pad where the host draws them, and on phones the entries to 按键布局 (Android) and iPad (an iPad).
func (p *page) layoutGroup(cx *core.Scope) core.Node {
	var rows []core.Node
	if p.mobile && offers(p.c, "shuangpin", "cantonese") {
		rows = append(rows, switchrow.Row{Title: locales.ShuangpinKeyHints(cx), Help: []string{locales.ShuangpinKeyHintsHelp(cx)}, TestID: "shuangpin-key-hints",
			Checked: prefs.Bool(p.st, KeyShuangpinHints, false), Disabled: p.notReady, OnChange: func(v bool) { p.st.Set(KeyShuangpinHints, v) }})
	}
	if p.mobile {
		rows = append(rows, switchrow.Row{Title: locales.QuanpinShift(cx), Help: []string{locales.QuanpinShiftHelp(cx)}, TestID: "quanpin-shift",
			Checked: prefs.Bool(p.st, KeyQuanpinShift, true), Disabled: p.notReady, OnChange: func(v bool) { p.st.Set(KeyQuanpinShift, v) }})
	}
	if p.c.Bool("touch_keyboard_split", false) {
		rows = append(rows, p.splitRows(cx)...)
	}
	if p.c.Bool("touch_one_handed_side_panel", false) || (p.c.Platform == hostenv.PlatformAndroid && cx.Env().Idiom() == core.IdiomTablet) {
		rows = append(rows, OneHandedRow(cx, p.st))
	}
	if p.c.Platform == hostenv.PlatformAndroid && OffersKeyLayout(p.c) && pageOffered(p.c, "key-layout-styles") {
		rows = append(rows, link(cx, locales.KeyLayout(cx), locales.KeyLayoutHelp(cx), "key-layout", KeyLayoutRoute))
	}
	if p.c.Platform == hostenv.PlatformIOS && cx.Env().Idiom() == core.IdiomTablet && pageOffered(p.c, "tablet") {
		rows = append(rows, link(cx, locales.Tablet(cx), locales.TabletHelp(cx), "tablet", TabletRoute))
	}
	if len(rows) == 0 {
		return nil
	}
	return row.Group{Title: locales.GroupLayout(cx), Rows: rows, TestID: "layout-group"}
}

// pageOffered reports whether sub-page id is registered and offered on this host.
func pageOffered(c caps.Caps, id string) bool {
	_, ok := shell.Lookup(id)
	return ok && c.Page(id)
}

// link is a row leading to another settings page.
func link(cx *core.Scope, title, help, id, route string) core.Node {
	return row.Row{Title: title, Help: []string{help}, TestID: id,
		Control: ui.Button{Text: locales.OpenPage(cx), Variant: ui.ButtonSecondary, TestID: id + "-open", OnPress: func() { shell.Navigate(cx, route) }}}
}

// OneHandedRow is 大屏单手时侧边显示数字键盘 (touch_one_handed_side_panel): on writes number_pad, off writes off, which client-core leaves out of the document; a value this version does not know reads off. The iPad page shows the same row.
func OneHandedRow(cx *core.Scope, st *prefs.Store) core.Node {
	value := prefs.String(st, KeyOneHanded, OneHandedOff)
	return switchrow.Row{Title: locales.OneHanded(cx), Help: []string{locales.OneHandedHelp(cx)}, TestID: "one-handed",
		Checked: func() bool { return value() == OneHandedNumberPad }, Disabled: func() bool { return st.State() != prefs.Ready },
		OnChange: func(on bool) {
			if on {
				st.Set(KeyOneHanded, OneHandedNumberPad)
			} else {
				st.Set(KeyOneHanded, OneHandedOff)
			}
		}}
}

// splitRows are the split keyboard's switch, its portrait switch, the width it starts at and the gap between its halves; the last three are off while the switch is (TouchSplitKeyboardRows).
func (p *page) splitRows(cx *core.Scope) []core.Node {
	enabled := prefs.Bool(p.st, KeySplit, false)
	off := func() bool { return p.notReady() || !enabled() }
	return []core.Node{
		switchrow.Row{Title: locales.Split(cx), Help: []string{locales.SplitHelp(cx)}, TestID: "split", Checked: enabled, Disabled: p.notReady,
			OnChange: func(v bool) { p.st.Set(KeySplit, v) }},
		switchrow.Row{Title: locales.SplitPortrait(cx), Help: []string{locales.SplitPortraitHelp(cx)}, TestID: "split-portrait",
			Checked: prefs.Bool(p.st, KeySplitPortrait, false), Disabled: off, OnChange: func(v bool) { p.st.Set(KeySplitPortrait, v) }},
		sliderrow.Row{Title: locales.SplitThreshold(cx), TestID: "split-threshold", Min: SplitThresholdMin, Max: SplitThresholdMax, Step: SplitThresholdStep,
			Value: prefs.Float(p.st, KeySplitThreshold, SplitThresholdDefault), Disabled: off,
			Format:   func(v float64) string { return locales.Dp(cx, strconv.Itoa(int(v))) },
			OnCommit: func(v float64) { p.st.Set(KeySplitThreshold, int(v)) }},
		sliderrow.Row{Title: locales.SplitGap(cx), TestID: "split-gap", Min: SplitGapMin, Max: SplitGapMax, Step: SplitGapStep,
			Value: prefs.Float(p.st, KeySplitGap, SplitGapDefault), Disabled: off,
			Format:   func(v float64) string { return locales.Percent(cx, strconv.Itoa(int(v))) },
			OnCommit: func(v float64) { p.st.Set(KeySplitGap, int(v)) }},
	}
}

// gestureGroup is 九键滑动输入数字 on phones whose edition has pinyin nine-key; it writes the shared preference, and a value missing or unknown reads off, as the keyboard's NineKeySwipePolicy does.
func (p *page) gestureGroup(cx *core.Scope) core.Node {
	if !p.mobile || !offers(p.c, "quanpin") {
		return nil
	}
	stored := prefs.String(p.st, KeyNineKeySwipe, "off")
	value := func() string {
		if v := stored(); v == "up" || v == "down" {
			return v
		}
		return "off"
	}
	return row.Group{Title: locales.GroupGestures(cx), TestID: "gesture-group", Rows: []core.Node{
		selectrow.Row[string]{Title: locales.NineKeySwipe(cx), Help: []string{locales.NineKeySwipeHelp(cx)}, TestID: "nine-key-swipe",
			Options: []ui.Option[string]{
				{Value: "off", Label: locales.SwipeOff(cx), TestID: "nine-key-swipe-off"},
				{Value: "up", Label: locales.SwipeUp(cx), TestID: "nine-key-swipe-up"},
				{Value: "down", Label: locales.SwipeDown(cx), TestID: "nine-key-swipe-down"},
			},
			Value: value, Disabled: p.notReady, OnChange: func(v string) { p.st.Set(KeyNineKeySwipe, v) }},
	}}
}

// feedbackGroup is the phone's 音效: which installed key sound pack plays, from the plugin catalog (touchKeySoundPacks). The row waits for the catalog and stays away when it lists no key pack; a selected pack the catalog lacks shows as not found rather than as the first pack.
func (p *page) feedbackGroup(cx *core.Scope) core.Node {
	packs := core.NewSignalFunc[[]SoundPack](cx, nil, nil)
	if p.client != nil && p.client.Has("plugins") && p.paths.PreferencesDirectory != "" {
		var catalog struct {
			Packages []SoundPack `json:"packages"`
		}
		params := map[string]any{"state_root": p.paths.PreferencesDirectory, "action": map[string]any{"operation": "catalog"}}
		if dir := soundPacksDirectory(p.env); dir != "" {
			params["sound_packs"] = dir
		}
		rust.Do(cx, func(ctx context.Context) error { return p.client.Call(ctx, "plugins", params, &catalog) }, func(err error) {
			if err == nil {
				packs.Set(keySoundPacks(catalog.Packages))
			}
		})
	}
	selected := prefs.String(p.st, KeySoundPack, DefaultSoundPack)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		list := packs.Get()
		if len(list) == 0 {
			return core.Group{}
		}
		return core.Dynamic(func(cx *core.Scope) core.Node {
			current := selected()
			var options []ui.Option[string]
			listed := false
			for _, pk := range list {
				listed = listed || pk.ID == current
				name := pk.Name
				if name == "" {
					name = pk.ID
				}
				options = append(options, ui.Option[string]{Value: pk.ID, Label: name, TestID: "sound-pack-" + pk.ID})
			}
			if !listed {
				options = append([]ui.Option[string]{{Value: current, Label: locales.SoundPackMissing(cx, current), TestID: "sound-pack-missing"}}, options...)
			}
			return row.Group{Title: locales.GroupFeedback(cx), TestID: "feedback-group", Rows: []core.Node{
				selectrow.Row[string]{Title: locales.SoundPack(cx), Help: []string{locales.SoundPackHelp(cx)}, TestID: "sound-pack", Options: options,
					Value: selected, Disabled: p.notReady, OnChange: func(v string) { p.st.Set(KeySoundPack, v) }},
			}}
		})
	})
}

// quickSymbolsGroup is the iPhone keyboard's 快捷符号 (touch_quick_punctuation_symbols): the field is split into characters and handed to touch_quick_symbols, which keeps up to twelve distinct single characters and gives the shared default for none, and the list it answers is saved.
func (p *page) quickSymbolsGroup(cx *core.Scope) core.Node {
	problem := core.NewSignal(cx, "")
	value := func() string {
		var out []string
		if list, ok := p.st.Get(KeyQuickSymbols).([]any); ok {
			for _, v := range list {
				if s, ok := v.(string); ok {
					out = append(out, s)
				}
			}
		}
		return strings.Join(out, "")
	}
	commit := func(text string) {
		problem.Set("")
		var normalized []string
		call(cx, func(ctx context.Context) error {
			return p.client.Call(ctx, "touch_quick_symbols", map[string]any{"symbols": graphemes(text)}, &normalized)
		}, func(reason string) {
			if reason != "" {
				problem.Set(locales.QuickSymbolsFailed(cx, reason))
				return
			}
			list := make([]any, len(normalized))
			for i, s := range normalized {
				list[i] = s
			}
			p.st.Set(KeyQuickSymbols, list)
		})
	}
	field := textrow.Row{Title: locales.QuickSymbols(cx), Placeholder: locales.QuickSymbolsPlaceholder(cx), Value: value, OnCommit: commit, TestID: "quick-symbols",
		Disabled: func() bool { return p.notReady() || p.client == nil || !p.client.Has("touch_quick_symbols") }}
	return row.Group{Title: locales.GroupQuickSymbols(cx), Help: []string{locales.QuickSymbolsHelp(cx)}, Note: problem.Get, TestID: "quick-symbols-group",
		Rows: []core.Node{field}}
}

// trackpadGroup is Android's 文本编辑触控板 (android_text_trackpad): its switches and two distances, whose defaults and ranges come from text_trackpad_options; until they do the group says it is not ready.
func (p *page) trackpadGroup(cx *core.Scope) core.Node {
	options := core.NewSignalFunc[*Trackpad](cx, nil, nil)
	failed := core.NewSignal(cx, false)
	var answer Trackpad
	rust.Do(cx, func(ctx context.Context) error { return p.client.Call(ctx, "text_trackpad_options", nil, &answer) }, func(err error) {
		if err != nil || !answer.valid() {
			failed.Set(true)
			return
		}
		options.Set(&answer)
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		o := options.Get()
		if o == nil {
			note := func() string { return "" }
			if failed.Get() {
				note = func() string { return locales.TrackpadNotReady(cx) }
			}
			return row.Group{Title: locales.GroupTrackpad(cx), Note: note, TestID: "trackpad-group"}
		}
		boolOf := func(key string) bool { b, _ := o.Defaults[key].(bool); return b }
		numOf := func(key string) float64 { f, _ := number(o.Defaults[key]); return f }
		toggle := func(key, title, help string) core.Node {
			var h []string
			if help != "" {
				h = []string{help}
			}
			return switchrow.Row{Title: title, Help: h, TestID: "trackpad-" + key, Disabled: p.notReady,
				Checked: prefs.Bool(p.st, KeyTrackpad+"."+key, boolOf(key)), OnChange: func(v bool) { p.st.Set(KeyTrackpad+"."+key, v) }}
		}
		distance := func(key, title, help string, r Range) core.Node {
			return sliderrow.Row{Title: title, Help: []string{help}, TestID: "trackpad-" + key, Min: float64(r.Minimum), Max: float64(r.Maximum), Step: 1,
				Value: prefs.Float(p.st, KeyTrackpad+"."+key, numOf(key)), Disabled: p.notReady,
				Format:   func(v float64) string { return locales.Dp(cx, strconv.Itoa(int(v))) },
				OnCommit: func(v float64) { p.st.Set(KeyTrackpad+"."+key, int(v)) }}
		}
		return row.Group{Title: locales.GroupTrackpad(cx), TestID: "trackpad-group", Rows: []core.Node{
			toggle("enabled", locales.TrackpadEnabled(cx), locales.TrackpadEnabledHelp(cx)),
			toggle("hold_to_open", locales.TrackpadHold(cx), locales.TrackpadHoldHelp(cx)),
			distance("horizontal_dp", locales.TrackpadHorizontal(cx), locales.TrackpadHorizontalHelp(cx), o.Horizontal),
			distance("vertical_dp", locales.TrackpadVertical(cx), locales.TrackpadVerticalHelp(cx), o.Vertical),
			toggle("tap_selection", locales.TrackpadTapSelection(cx), locales.TrackpadTapSelectionHelp(cx)),
			toggle("haptics", locales.TrackpadHaptics(cx), locales.TrackpadHapticsHelp(cx)),
			toggle("trail", locales.TrackpadTrail(cx), ""),
			toggle("magnifier", locales.TrackpadMagnifier(cx), locales.TrackpadMagnifierHelp(cx)),
		}}
	})
}

// appearanceGroup points at the 主题 page, where the keyboard's theme and its light or dark override live; a host whose surfaces all follow the colour mode says the keyboard follows the 主题 page.
func (p *page) appearanceGroup(cx *core.Scope) core.Node {
	help := locales.AppearanceHelp(cx)
	if p.c.Bool("surface_themes_follow", false) {
		help = locales.AppearanceHelpFollow(cx)
	}
	return row.Group{Title: locales.GroupAppearance(cx), TestID: "appearance-group", Rows: []core.Node{
		row.Row{Title: locales.Appearance(cx), Help: []string{help}, TestID: "appearance",
			Control: ui.Button{Text: locales.OpenPage(cx), Variant: ui.ButtonSecondary, TestID: "appearance-open",
				OnPress: func() { shell.Navigate(cx, SkinRoute) }}},
	}}
}

// deviceGroup leads a phone to its own keyboard page for what only the device stores and Rust cannot reach: the key sound and vibration switches, the swipe and glide gestures, the floating keyboard and the like.
func (p *page) deviceGroup(cx *core.Scope) core.Node {
	if !p.mobile || !p.c.Can(platform.CanOpenLegacy) {
		return nil
	}
	problem := core.NewSignal(cx, "")
	return row.Group{TestID: "device-group", Rows: []core.Node{
		row.Row{Title: locales.DeviceSettings(cx), Help: []string{locales.DeviceSettingsHelp(cx)}, Problem: problem.Get, TestID: "device-settings",
			Control: ui.Button{Text: locales.OpenPage(cx), Variant: ui.ButtonSecondary, TestID: "device-settings-open",
				OnPress: func() {
					problem.Set("")
					legacy.Open(cx, legacy.Route(ID), func(err error) {
						if err != nil {
							problem.Set(locales.DeviceSettingsFailed(cx, err.Error()))
						}
					})
				}}},
	}}
}
