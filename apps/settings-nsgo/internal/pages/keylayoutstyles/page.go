// Package keylayoutstyles is Android's 按键布局 settings page (route settings:key-layout-styles), a sub-page of 屏幕键盘, as KeyLayoutStylesPage.java draws it: a segmented control of the keyboard types the edition has (26, 14/18 and 9 keys), the whole keyboard of the type in its selected style with the keys the style changes ringed, the style chips and the style's side effect, the 符 and 123 swap and the 中/英 position, the 14/18-key letter widths, the nine-key sidebar, the number pad's space and its sidebar, and the top number row. Every item is a shared preference and syncs with the account.
//
// Switching the segmented control writes nothing; a chip or a switch writes its preference at once. The two sidebar tables open an editor that orders the symbols by dragging a row's handle or with its up and down buttons, deletes, adds from the common symbols or a typed one, and saves only that table. Before reading the preferences the page has the Android host move the device's old layout settings into them (native.migrate_key_layout), so it shows the migrated choices.
package keylayoutstyles

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/keylayoutstyles/locales"
	"msime/settings-nsgo/internal/pages/screenkeyboard"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/shell"
	kp "msime/settings-nsgo/internal/widgets/keyboardpreview"
	"msime/settings-nsgo/internal/widgets/reorder"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// ID is the page's route id.
const ID = "key-layout-styles"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Keyboard, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// page is one showing of the page.
type page struct {
	st     *prefs.Store
	groups Groups
	kinds  []Kind
	// picked is the kind the user switched to, -1 until they do: until then the control follows the keyboard in use.
	picked *core.Signal[int]
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	st := prefs.Use(cx)
	groups := GroupsOf(screenkeyboard.Schemes(c))
	p := &page{st: st, groups: groups, kinds: groups.Kinds(), picked: core.NewSignal(cx, -1)}
	if st == nil || !groups.Any() {
		return core.View{TestID: "key-layout-styles"}
	}
	if c.Platform == hostenv.PlatformAndroid && c.Can(platform.CanCallNative) {
		p.migrate(cx, platform.Use(cx))
	}
	letters := newEditor(cx, st, KeyLetterSidebar, DefaultLetterSymbols, locales.NineSidebar(cx), locales.NineSidebarNote(cx), "letter-editor")
	digits := newEditor(cx, st, KeyDigitSidebar, DefaultDigitSymbols, locales.DigitSidebar(cx), locales.DigitSidebarNote(cx), "digit-editor")
	children := []core.Node{}
	if len(p.kinds) > 0 {
		children = append(children, p.styleSection(cx, letters)...)
	}
	children = append(children, p.numberPadSection(cx, digits))
	if groups.NumberRow() {
		children = append(children, row.Group{TestID: "number-row-group", Rows: []core.Node{
			switchrow.Row{Title: locales.NumberRow(cx), Help: []string{locales.NumberRowHelp(cx)}, TestID: "number-row",
				Checked: prefs.Bool(st, KeyNumberRow, false), Disabled: p.notReady, OnChange: func(v bool) { st.Set(KeyNumberRow, v) }},
		}})
	}
	children = append(children, letters.dialog(cx), digits.dialog(cx))
	return core.View{TestID: "key-layout-styles", Style: core.Style{Gap: 16}, Children: children}
}

func (p *page) notReady() bool { return p.st.State() != prefs.Ready }

// migrate asks the Android host to move the old device settings into the shared preferences and reads them again after. A host that cannot keeps them for next time, as the Java page does when the migration fails.
func (p *page) migrate(cx *core.Scope, sh platform.Shell) {
	var ctx context.Context
	cx.Run(func() { ctx = cx.Context() })
	go func() {
		_, err := sh.CallNative(ctx, platform.NativeMigrateKeyLayout, nil)
		cx.Post(func() {
			if err == nil {
				p.st.Reload()
			}
		})
	}()
}

func (p *page) str(key, def string) string {
	if s, ok := p.st.Get(key).(string); ok {
		return s
	}
	return def
}

// current reads the Chinese keyboard in use, as the keyboard page's 中文键盘 row does: the touch scheme selected in touch_keyboard_schemes, else the one scheme and touch_keyboard_layout make.
func (p *page) current() Current {
	c := Current{ShuangpinLayout: p.str("touch_shuangpin_layout", "twenty_six_key"), WubiLayout: p.str("touch_wubi_layout", "twenty_six_key")}
	if m, ok := p.st.Get("touch_keyboard_schemes").(map[string]any); ok {
		if s, ok := m["selected"].(string); ok && s != "" {
			list, listed := m["enabled"].([]any)
			if !listed || slices.Contains(list, any(s)) {
				c.Scheme = s
				return c
			}
		}
	}
	scheme, layout := p.str("scheme", "quanpin"), p.str("touch_keyboard_layout", "twenty_six_key")
	switch {
	case scheme == "quanpin" && (layout == "nine_key" || layout == "nine_key_shuangpin" || layout == "fourteen_key" || layout == "eighteen_key"):
		c.Scheme = layout
	case scheme == "shuangpin":
		profile := p.str("shuangpin_profile", "xiaohe")
		if profile == "custom" || profile == "smart_abc" || profile == "" {
			profile = "xiaohe"
		}
		c.Scheme = profile
	default:
		c.Scheme = scheme
	}
	return c
}

// kind is the type the control shows.
func (p *page) kind() Kind {
	if k := p.picked.Get(); k >= 0 && slices.Contains(p.kinds, Kind(k)) {
		return Kind(k)
	}
	return InitialKind(p.kinds, p.current())
}

// layout is what the picture of the shown type follows.
func (p *page) layout() Layout {
	k := p.kind()
	return Layout{Kind: k, Style: k.Parse(p.st.Get(k.Preference())), NumberRow: prefs.Bool(p.st, KeyNumberRow, false)(), Eighteen: Eighteen(p.current()),
		SymbolFirst: prefs.Bool(p.st, KeySymbolFirst, false)(), LanguageLeft: LanguageLeft(p.st.Get(KeyLanguageSide)),
		Sidebar: Stored(p.st.Get(KeyLetterSidebar)), Varied: Varied(p.st.Get(KeyLetterWidths))}
}

func kindTitle(cx *core.Scope, k Kind) string {
	switch k {
	case Fourteen:
		return locales.KindFourteen(cx)
	case Nine:
		return locales.KindNine(cx)
	}
	return locales.KindTwentySix(cx)
}

func styleTitle(cx *core.Scope, k Kind, s Style) string {
	switch s {
	case CommaPeriod:
		if k == Nine {
			return locales.StyleNinePunctuation(cx)
		}
		return locales.StyleCommaPeriod(cx)
	case LongSpace:
		return locales.StyleLongSpace(cx)
	case Emoji:
		return locales.StyleEmoji(cx)
	case TallReturn:
		return locales.StyleTallReturn(cx)
	}
	return locales.StyleStandard(cx)
}

func noteText(cx *core.Scope, key string) string {
	switch key {
	case "long_space":
		return locales.NoteLongSpace(cx)
	case "emoji":
		return locales.NoteEmoji(cx)
	case "tall_return":
		return locales.NoteTallReturn(cx)
	}
	return ""
}

// palette paints the picture in the app's own theme, as KeyLayoutPreview does: the card behind, keys a step lighter than it, function keys in the soft accent and the return key in the accent.
func palette(cx *core.Scope) func() kp.Palette {
	colors := ui.ColorsOf(cx)
	return func() kp.Palette {
		board := colors.Surface()
		character := colors.Raised()
		if cx.Env().Dark() {
			character = ui.Mix(board, colors.Text(), 0.16)
		}
		return kp.Palette{Background: board, Key: character, Text: colors.Text(), Accent: colors.Accent(), Action: colors.AccentFill(),
			ActionText: colors.Text(), OnAccent: colors.OnAccent(), KeyOpacity: 1}
	}
}

// chips is a row of equal choices, the selected one filled; pressing the selected one does nothing.
func chips[T comparable](label string, options []T, title func(T) string, selected func() T, choose func(T), disabled func() bool, testID func(T) string) core.Node {
	var buttons []core.Node
	for _, o := range options {
		buttons = append(buttons, core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(0)}, Children: []core.Node{
			ui.ToggleButton{Text: title(o), TestID: testID(o), Disabled: disabled,
				On: func() bool { return selected() == o },
				OnChange: func(bool) {
					if selected() != o {
						choose(o)
					}
				}}}})
	}
	return ui.ToggleGroup{Label: label, Children: buttons, Style: core.Style{AlignSelf: core.AlignStretch, Gap: 6}}
}

// styleSection is the control, the picture, the chips and note, the switches under them, the 14/18-key letter widths and the nine-key sidebar row; which of the last show follows the type shown.
func (p *page) styleSection(cx *core.Scope, letters *editor) []core.Node {
	st := p.st
	var out []core.Node
	if len(p.kinds) > 1 {
		var options []ui.Option[Kind]
		for _, k := range p.kinds {
			options = append(options, ui.Option[Kind]{Value: k, Label: kindTitle(cx, k), TestID: "kind-" + strconv.Itoa(int(k))})
		}
		out = append(out, ui.Tabs[Kind]{Options: options, Value: p.kind, OnChange: func(k Kind) { p.picked.Set(int(k)) }, Equal: true,
			Label: locales.KindLabel(cx), TestID: "kind"})
	}
	out = append(out, kp.Board{Rows: func() [][]kp.Key { return Rows(p.layout()) }, Geometry: kp.CompactGeometry, Palette: palette(cx),
		Highlights: func() map[string]bool { return Highlights(p.layout()) }, KeyRadius: 5, FrameRadius: 12, MaxWidth: 520,
		Label: locales.PreviewLabel(cx), TestID: "layout-preview"})
	// The chips are built again only when the kind shown changes: kind reads the preferences, and building them on every change of those would replace a chip under a press that a save or a reload lands during.
	kind := core.NewMemo(cx, p.kind)
	out = append(out, core.Dynamic(func(cx *core.Scope) core.Node {
		k := kind.Get()
		return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			chips(locales.StyleLabel(cx, kindTitle(cx, k)), k.Styles(), func(s Style) string { return styleTitle(cx, k, s) },
				func() Style { return k.Parse(st.Get(k.Preference())) }, func(s Style) { st.Set(k.Preference(), string(s)) }, p.notReady,
				func(s Style) string { return "style-" + string(s) }),
			core.Show{When: func() bool { return Note(k, k.Parse(st.Get(k.Preference()))) != "" }, Then: func(cx *core.Scope) core.Node {
				t := ui.Textf(func() string { return noteText(cx, Note(k, k.Parse(st.Get(k.Preference())))) }, 12.5, ui.Regular, ui.ColorsOf(cx).Muted)
				t.TestID = "style-note"
				t.Style.Padding = core.Symmetric(0, 12)
				return t
			}},
		}}
	}))
	var switches []core.Node
	if slices.Contains(p.kinds, TwentySix) {
		switches = append(switches, core.Show{When: func() bool { return p.kind() == TwentySix }, Then: func(cx *core.Scope) core.Node {
			return switchrow.Row{Title: locales.SymbolFirst(cx), Help: []string{locales.SymbolFirstHelp(cx)}, TestID: "symbol-first",
				Checked: prefs.Bool(st, KeySymbolFirst, false), Disabled: p.notReady, OnChange: func(v bool) { st.Set(KeySymbolFirst, v) }}
		}})
	}
	switches = append(switches, switchrow.Row{Title: locales.LanguageLeft(cx), Help: []string{locales.LanguageLeftHelp(cx)}, TestID: "language-left",
		Checked: func() bool { return LanguageLeft(st.Get(KeyLanguageSide)) }, Disabled: p.notReady,
		OnChange: func(v bool) {
			side := "right"
			if v {
				side = "left"
			}
			st.Set(KeyLanguageSide, side)
		}})
	out = append(out, row.Group{TestID: "style-switches", Rows: switches})
	if slices.Contains(p.kinds, Fourteen) {
		out = append(out, core.Show{When: func() bool { return p.kind() == Fourteen }, Then: func(cx *core.Scope) core.Node {
			return row.Group{Title: locales.LetterWidths(cx), Help: []string{locales.LetterWidthsHelp(cx)}, TestID: "letter-widths-group", Rows: []core.Node{
				core.View{Style: core.Style{Padding: core.Symmetric(10, 12)}, Children: []core.Node{
					chips(locales.LetterWidths(cx), []string{"equal", "varied"}, func(w string) string {
						if w == "varied" {
							return locales.WidthVaried(cx)
						}
						return locales.WidthEqual(cx)
					}, func() string {
						if Varied(st.Get(KeyLetterWidths)) {
							return "varied"
						}
						return "equal"
					}, func(w string) { st.Set(KeyLetterWidths, w) }, p.notReady, func(w string) string { return "width-" + w }),
				}},
			}}
		}})
	}
	if slices.Contains(p.kinds, Nine) {
		out = append(out, core.Show{When: func() bool { return p.kind() == Nine }, Then: func(cx *core.Scope) core.Node {
			return row.Group{TestID: "nine-sidebar-group", Rows: []core.Node{letters.row(cx, "nine-sidebar")}}
		}})
	}
	return out
}

// numberPadSection is 数字键盘: where the number pad's space goes and the row of its sidebar table.
func (p *page) numberPadSection(cx *core.Scope, digits *editor) core.Node {
	st := p.st
	titles := map[string]string{SpaceRightColumn: locales.SpaceRightColumn(cx), SpaceAfterZero: locales.SpaceAfterZero(cx), SpaceBeforeZero: locales.SpaceBeforeZero(cx)}
	return core.View{Style: core.Style{Gap: 16}, Children: []core.Node{
		row.Group{Title: locales.NumberPad(cx), Help: []string{locales.NumberPadHelp(cx)}, TestID: "number-pad-group", Rows: []core.Node{
			core.View{Style: core.Style{Padding: core.Symmetric(10, 12)}, Children: []core.Node{
				chips(locales.NumberPad(cx), NumberPadSpaces, func(s string) string { return titles[s] },
					func() string { return NumberPadSpace(st.Get(KeyNumberPadSpace)) }, func(s string) { st.Set(KeyNumberPadSpace, s) }, p.notReady,
					func(s string) string { return "space-" + s }),
			}},
		}},
		row.Group{TestID: "digit-sidebar-group", Rows: []core.Node{digits.row(cx, "digit-sidebar")}},
	}}
}

// editor edits one sidebar table: the order in a reorder list, deleting, adding a common symbol or a typed one, restoring the factory table, and saving that table alone, as NineKeySidebarSheet does.
type editor struct {
	st                *prefs.Store
	key               string
	defaults          []string
	title, note, test string
	open              *core.Signal[bool]
	draft             *core.Signal[[]string]
	adding            *core.Signal[bool]
	typed             *core.Signal[string]
}

func newEditor(cx *core.Scope, st *prefs.Store, key string, defaults []string, title, note, test string) *editor {
	return &editor{st: st, key: key, defaults: defaults, title: title, note: note, test: test,
		open: core.NewSignal(cx, false), draft: core.NewSignalFunc[[]string](cx, nil, nil), adding: core.NewSignal(cx, false), typed: core.NewSignal(cx, "")}
}

// shown is the table as the keyboard shows it: the factory one for an empty table.
func (e *editor) shown() []string { return Symbols(Stored(e.st.Get(e.key)), e.defaults) }

// row is the table's row: its title, the summary of what it shows and the button opening the editor on it.
func (e *editor) row(cx *core.Scope, id string) core.Node {
	return row.Row{Title: e.title, TestID: id,
		Status: func() string {
			return Summary(e.shown(), func(n int) string { return locales.SummaryMore(cx, strconv.Itoa(n)) })
		},
		Disabled: func() bool { return e.st.State() != prefs.Ready },
		Control: ui.Button{Text: locales.Edit(cx), Variant: ui.ButtonSecondary, TestID: id + "-edit", OnPress: func() {
			e.draft.Set(slices.Clone(e.shown()))
			e.adding.Set(false)
			e.typed.Set("")
			e.open.Set(true)
		}}}
}

func (e *editor) set(next []string) { e.draft.Set(next) }

func (e *editor) id(part string) string { return e.test + "-" + part }

// dialog is the editor itself.
func (e *editor) dialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	items := func() []reorder.Item {
		var out []reorder.Item
		for _, s := range e.draft.Get() {
			sym := s
			ordinal := ui.Textf(func() string { return Ordinal(slices.Index(e.draft.Get(), sym)) }, 13, ui.Regular, colors.Muted)
			ordinal.Style.MinWidth = core.Pt(28)
			ordinal.Style.TextAlign = core.TextAlignRight
			chip := core.View{Style: core.Style{Padding: core.Symmetric(2, 10), CornerRadius: 8, Background: colors.AccentFill()},
				Children: []core.Node{ui.Text(sym, 15, ui.Regular, colors.Text)}}
			remove := ui.IconButton{Icon: lucide.Trash, Label: locales.DeleteItem(cx, sym), TestID: e.id("delete-" + sym), OnPress: func() {
				e.set(slices.DeleteFunc(slices.Clone(e.draft.GetUntracked()), func(x string) bool { return x == sym }))
			}}
			out = append(out, reorder.Item{Key: sym, Label: locales.ItemLabel(cx, sym), Content: core.View{
				Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10},
				Children: []core.Node{ordinal, core.View{Style: core.Style{FlexGrow: 1, Direction: core.Row}, Children: []core.Node{chip}}, remove}}})
		}
		return out
	}
	list := reorder.List{TestID: e.id("order"), Items: items, OnMove: func(from, to int) {
		next := slices.Clone(e.draft.GetUntracked())
		moved := next[from]
		next = slices.Delete(next, from, from+1)
		e.set(slices.Insert(next, to, moved))
	}}
	room := func() bool { return len(e.draft.Get()) < MaxSymbols }
	invalid := func() string {
		d := e.draft.Get()
		if Valid(d) {
			return ""
		}
		if len(d) == 0 {
			return locales.InvalidEmpty(cx)
		}
		return locales.InvalidTooMany(cx, strconv.Itoa(MaxSymbols), strconv.Itoa(MaxTextUTF16))
	}
	choices := core.Show{When: e.adding.Get, Then: func(cx *core.Scope) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			var buttons []core.Node
			for _, s := range AddableChoices(e.draft.Get()) {
				sym := s
				buttons = append(buttons, ui.Button{Text: sym, Variant: ui.ButtonOutline, Label: locales.AddItem(cx, sym), TestID: e.id("add-" + sym),
					OnPress: func() {
						if Addable(e.draft.GetUntracked(), sym) != "" {
							e.set(append(slices.Clone(e.draft.GetUntracked()), sym))
						}
						e.adding.Set(false)
					}})
			}
			return core.View{TestID: e.id("choices"), Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8}, Children: buttons}
		})
	}}
	typed := func() string { return Addable(e.draft.Get(), e.typed.Get()) }
	body := []core.Node{
		row.Group{Title: locales.Order(cx), TestID: e.id("order-group"), Rows: []core.Node{list},
			Note: func() string {
				if len(e.draft.Get()) == 0 {
					return locales.Empty(cx)
				}
				return ""
			}},
		row.Group{TestID: e.id("actions"), Rows: []core.Node{
			row.Row{Title: locales.Restore(cx), TestID: e.id("restore"),
				Control: ui.Button{Text: locales.RestoreButton(cx), Variant: ui.ButtonSecondary, TestID: e.id("restore-button"),
					OnPress: func() { e.set(slices.Clone(e.defaults)) }}},
			row.Row{Title: locales.Add(cx), Help: []string{locales.AddHelp(cx, strconv.Itoa(MaxSymbols))}, TestID: e.id("add"), Disabled: func() bool { return !room() },
				Control: ui.Button{Text: locales.AddButton(cx), Variant: ui.ButtonSecondary, TestID: e.id("add-button"),
					OnPress: func() { e.adding.Set(!e.adding.GetUntracked()) }}},
			core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{choices}},
			row.Row{Title: locales.Type(cx), Help: []string{locales.TypeHelp(cx, strconv.Itoa(MaxSymbolCodePoints))}, TestID: e.id("type"), Stacked: true,
				Problem: func() string {
					if e.typed.Get() != "" && typed() == "" {
						return locales.TypeInvalid(cx, strconv.Itoa(MaxSymbolCodePoints))
					}
					return ""
				},
				Disabled: func() bool { return !room() },
				Control: core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
					core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
						ui.Input{Value: e.typed.Get, OnChange: e.typed.Set, Placeholder: locales.TypePlaceholder(cx), Label: locales.TypeLabel(cx),
							NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone, TestID: e.id("type-input")}}},
					ui.Button{Text: locales.TypeButton(cx), Variant: ui.ButtonSecondary, TestID: e.id("type-button"),
						Disabled: func() bool { return typed() == "" },
						OnPress: func() {
							if s := typed(); s != "" {
								e.set(append(slices.Clone(e.draft.GetUntracked()), s))
								e.typed.Set("")
							}
						}},
				}}},
		}},
		core.Show{When: func() bool { return invalid() != "" }, Then: func(cx *core.Scope) core.Node {
			t := ui.Textf(invalid, 12.5, ui.Regular, colors.Danger)
			t.TestID = e.id("invalid")
			return t
		}},
	}
	save := func() {
		d := e.draft.GetUntracked()
		if !Valid(d) {
			return
		}
		stored := ToPreference(d, e.defaults)
		list := make([]any, len(stored))
		for i, s := range stored {
			list[i] = s
		}
		e.st.Set(e.key, list)
		e.open.Set(false)
	}
	return ui.Dialog{Open: e.open.Get, OnOpenChange: func(o bool, _ base.Reason) { e.open.Set(o) }, Title: e.title, Description: e.note,
		TestID: e.test, Children: []core.Node{ui.ScrollView{Style: core.Style{MaxHeight: core.Pt(520)}, ContentStyle: core.Style{Gap: 12}, Children: body}},
		Footer: []core.Node{
			ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: e.id("cancel"), OnPress: func() { e.open.Set(false) }},
			ui.Button{Text: locales.Save(cx), TestID: e.id("save"), Disabled: func() bool { return invalid() != "" }, OnPress: save},
		}}
}
