package editor

import (
	"context"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/skin"
	"msime/settings-nsgo/internal/pages/skin/editor/keyboard"
	"msime/settings-nsgo/internal/pages/skin/editor/locales"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/colorrow"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/sliderrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// KeyboardID is the 键盘皮肤 tab's id on the 主题 page.
const KeyboardID = "keyboard"

// KeyboardOrder places it after 制作皮肤.
const KeyboardOrder = 35

// aiTab is the AI 皮肤 tab (skin/ai) the designer's AI entry leads to.
const aiTab = "ai"

// historyLimit is how many steps undo keeps (useTouchKeyboardSkinEditorState).
const historyLimit = 30

func init() {
	skin.RegisterTab(KeyboardID, KeyboardOrder, locales.KeyboardTab, NewKeyboard, KeyboardOffered)
}

// KeyboardOffered reports whether the host has a custom touch keyboard to design: the phones and the Linux desktop, whose screen keyboard draws the design, with the library and the design catalog in their core.
func KeyboardOffered(cx *core.Scope) bool {
	c := caps.Use(cx)
	client := rust.Use(cx)
	return (c.Mobile || c.Platform == hostenv.PlatformLinux) && client != nil && client.Has("custom_skin_library") && client.Has("keyboard_skin_design")
}

// keyboardTab is one showing of the designer.
type keyboardTab struct {
	cx        *core.Scope
	st        *prefs.Store
	client    *rust.Client
	stateRoot string

	catalog  *core.Resource[keyboard.Catalog]
	category *core.Signal[string]
	undo     *core.Signal[[]keyboard.Design]
	redo     *core.Signal[[]keyboard.Design]

	saved      *core.Signal[[]keyboard.Saved]
	loaded     *core.Signal[bool]
	busy       *core.Signal[bool]
	notice     *core.Signal[string]
	photoErr   *core.Signal[string]
	naming     *core.Signal[*naming]
	name       *core.Signal[string]
	confirming *core.Signal[*libraryConfirm]
}

// naming is the open name dialog: creating a design, or renaming saved one id.
type naming struct{ id string }

// libraryConfirm is the open question before a saved design is updated with the current one or deleted.
type libraryConfirm struct {
	operation string
	item      keyboard.Saved
}

// Categories of the designer.
const (
	catBackground = "background"
	catKeys       = "keys"
	catText       = "text"
	catDesign     = "design"
	catMine       = "mine"
)

// NewKeyboard builds the designer.
func NewKeyboard(cx *core.Scope) core.Node {
	st := prefs.Use(cx)
	client := rust.Use(cx)
	if st == nil || client == nil {
		return core.View{}
	}
	t := &keyboardTab{cx: cx, st: st, client: client, stateRoot: keyboard.StateRoot(hostenv.UsePaths(cx)),
		category: core.NewSignal(cx, catBackground), undo: core.NewSignalFunc[[]keyboard.Design](cx, nil, never), redo: core.NewSignalFunc[[]keyboard.Design](cx, nil, never),
		saved: core.NewSignalFunc[[]keyboard.Saved](cx, nil, never), loaded: core.NewSignal(cx, false), busy: core.NewSignal(cx, false),
		notice: core.NewSignal(cx, ""), photoErr: core.NewSignal(cx, ""), naming: core.NewSignal[*naming](cx, nil), name: core.NewSignal(cx, ""),
		confirming: core.NewSignal[*libraryConfirm](cx, nil)}
	t.catalog = core.NewResource(cx, func() (struct{}, bool) { return struct{}{}, true },
		func(ctx context.Context, _ struct{}, _ core.ResourceInfo) (keyboard.Catalog, error) {
			return keyboard.LoadCatalog(ctx, client)
		})
	t.loadLibrary()
	colors := ui.ColorsOf(cx)
	title := ui.Text(locales.KeyboardTitle(cx), 15, ui.Medium, colors.Text)
	title.Role = core.RoleHeader
	header := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: []core.Node{
		title, row.Help{Title: locales.KeyboardTitle(cx), Paragraphs: []string{locales.KeyboardAutosave(cx)}, TestID: "designer-help"}}}
	children := []core.Node{header, t.previewCard(cx)}
	if show := shell.TabSwitch(cx, aiTab); show != nil {
		children = append(children, ui.Button{Text: locales.AiEntry(cx), Label: locales.AiEntryLabel(cx), Variant: ui.ButtonSecondary, TestID: "ai-entry",
			Disabled: t.busy.Get, OnPress: show})
	}
	children = append(children, t.libraryNotice(cx), t.categoryTabs(cx), core.Dynamic(t.controls), t.nameDialog(cx), t.confirmDialog(cx))
	return core.View{TestID: "keyboard-designer", Label: locales.KeyboardDesigner(cx), Style: core.Style{Gap: 16}, Children: children}
}

func (t *keyboardTab) design() keyboard.Design { return keyboard.Current(t.st) }

// apply changes the design, recording the previous one for undo unless record is false; an unchanged design records nothing.
func (t *keyboardTab) apply(next keyboard.Design, record bool) {
	next = keyboard.Normalize(next)
	current := core.Untracked(t.cx, t.design)
	if keyboard.Equal(next, current) {
		return
	}
	if record {
		undo := append(append([]keyboard.Design(nil), t.undo.GetUntracked()...), current)
		if len(undo) > historyLimit {
			undo = undo[len(undo)-historyLimit:]
		}
		t.undo.Set(undo)
		t.redo.Set(nil)
	}
	keyboard.Keep(t.st, next)
}

func (t *keyboardTab) patch(change func(d *keyboard.Design)) {
	d := core.Untracked(t.cx, t.design)
	change(&d)
	t.apply(d, true)
}

func (t *keyboardTab) stepBack() {
	undo := t.undo.GetUntracked()
	if len(undo) == 0 {
		return
	}
	prev := undo[len(undo)-1]
	t.undo.Set(undo[:len(undo)-1])
	redo := append(append([]keyboard.Design(nil), t.redo.GetUntracked()...), core.Untracked(t.cx, t.design))
	if len(redo) > historyLimit {
		redo = redo[len(redo)-historyLimit:]
	}
	t.redo.Set(redo)
	t.apply(prev, false)
}

func (t *keyboardTab) stepForward() {
	redo := t.redo.GetUntracked()
	if len(redo) == 0 {
		return
	}
	next := redo[len(redo)-1]
	t.redo.Set(redo[:len(redo)-1])
	undo := append(append([]keyboard.Design(nil), t.undo.GetUntracked()...), core.Untracked(t.cx, t.design))
	if len(undo) > historyLimit {
		undo = undo[len(undo)-historyLimit:]
	}
	t.undo.Set(undo)
	t.apply(next, false)
}

func (t *keyboardTab) previewCard(cx *core.Scope) core.Node {
	selected := func() bool { return keyboard.Selected(t.st) }
	useText := func() string {
		if selected() {
			return locales.InUse(cx)
		}
		return locales.UseSkin(cx)
	}
	bar := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
		ui.Button{Text: locales.Undo(cx), Label: locales.UndoLabel(cx), Variant: ui.ButtonGhost, TestID: "design-undo", OnPress: t.stepBack,
			Disabled: func() bool { return len(t.undo.Get()) == 0 }},
		ui.Button{Text: locales.Redo(cx), Label: locales.RedoLabel(cx), Variant: ui.ButtonGhost, TestID: "design-redo", OnPress: t.stepForward,
			Disabled: func() bool { return len(t.redo.Get()) == 0 }},
		core.View{Style: core.Style{FlexGrow: 1}},
		ui.Button{Text: locales.SaveDesign(cx), Variant: ui.ButtonSecondary, TestID: "design-save", OnPress: t.beginCreate,
			Disabled: func() bool { return t.busy.Get() || len(t.saved.Get()) >= keyboard.LibraryLimit }},
		core.Dynamic(func(cx *core.Scope) core.Node {
			return ui.Button{Text: useText(), Variant: ui.ButtonPrimary, TestID: "design-use", Disabled: selected,
				OnPress: func() { keyboard.Use(t.st, core.Untracked(cx, t.design)) }}
		}),
	}}
	return core.View{Style: core.Style{Gap: 10, Padding: core.All(12), CornerRadius: 12, BorderWidth: 1, BorderColor: ui.ColorsOf(cx).Border()},
		Children: []core.Node{keyboard.Preview{Design: t.design, Label: locales.KeyboardPreview(cx), TestID: "design-preview"}, bar}}
}

func (t *keyboardTab) categoryTabs(cx *core.Scope) core.Node {
	opts := []ui.Option[string]{
		{Value: catBackground, Label: locales.CatBackground(cx), TestID: "cat-background"},
		{Value: catKeys, Label: locales.CatKeys(cx), TestID: "cat-keys"},
		{Value: catText, Label: locales.CatText(cx), TestID: "cat-text"},
		{Value: catDesign, Label: locales.CatDesign(cx), TestID: "cat-design"},
		{Value: catMine, Label: locales.CatMine(cx), TestID: "cat-mine"},
	}
	return ui.Tabs[string]{Variant: ui.TabsSegmented, Label: locales.Categories(cx), Options: opts, Value: t.category.Get, OnChange: t.category.Set}
}

func (t *keyboardTab) controls(cx *core.Scope) core.Node {
	switch t.category.Get() {
	case catKeys:
		return t.keysControls(cx)
	case catText:
		return t.textControls(cx)
	case catDesign:
		return t.designControls(cx)
	case catMine:
		return t.mineControls(cx)
	}
	return t.backgroundControls(cx)
}

// rgbRow edits one opaque design colour.
func (t *keyboardTab) rgbRow(cx *core.Scope, id, title string, get func(keyboard.Design) uint32, set func(*keyboard.Design, uint32)) core.Node {
	return colorrow.Row{Title: title, TestID: id, Value: func() string { return strings.ToUpper(keyboard.Hex(get(t.design()))) },
		OnChange: func(hex string) {
			v, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
			if err != nil {
				return
			}
			t.patch(func(d *keyboard.Design) { set(d, uint32(v)) })
		}}
}

func percent(v float64) string { return strconv.Itoa(int(math.Round(v*100))) + "%" }

func (t *keyboardTab) slider(id, title string, lo, hi, step float64, format func(float64) string, get func(keyboard.Design) float64, set func(*keyboard.Design, float64)) core.Node {
	return sliderrow.Row{Title: title, Min: lo, Max: hi, Step: step, Format: format, TestID: id,
		Value: func() float64 { return get(t.design()) }, OnCommit: func(v float64) { t.patch(func(d *keyboard.Design) { set(d, v) }) }}
}

func (t *keyboardTab) backgroundControls(cx *core.Scope) core.Node {
	gradient := func() bool { return t.design().GradientEnd != nil }
	photo := func() bool { return t.design().Photo != "" }
	presets := core.Dynamic(func(cx *core.Scope) core.Node {
		cat, ok := t.catalog.Get()
		if !ok {
			return core.View{Style: core.Style{Padding: core.All(12)}, Children: []core.Node{ui.Spinner{}}}
		}
		colors := ui.ColorsOf(cx)
		var cells []core.Node
		for i, bd := range cat.Backgrounds {
			b := bd
			chosen := func() bool { return b.Chosen(t.design()) }
			end := b.Start
			if b.End != nil {
				end = *b.End
			}
			swatch := core.View{Style: core.Style{Width: core.Pt(56), Height: core.Pt(40), CornerRadius: 8, BorderWidth: 2,
				Gradients: []core.Gradient{core.LinearGradient(135, core.RGB(b.Start), core.RGB(end))}},
				StyleFunc: func() core.Style {
					if chosen() {
						return core.Style{BorderColor: colors.Accent()}
					}
					return core.Style{BorderColor: core.RGBA(0, 0)}
				}}
			cells = append(cells, core.View{Role: core.RoleButton, Accessible: true, Label: locales.BackdropLabel(cx, b.Title), TestID: "backdrop-" + strconv.Itoa(i),
				Selected: chosen, OnPress: func(core.PressEvent) { t.patch(func(d *keyboard.Design) { *d = b.Apply(*d) }) },
				Style:    core.Style{Gap: 4, AlignItems: core.AlignCenter},
				Children: []core.Node{swatch, ui.Text(b.Title, 11.5, ui.Regular, colors.Muted)}})
		}
		return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 10, Padding: core.Symmetric(8, 12)}, Children: cells}
	})
	gradientOn := core.NewMemo(cx, gradient)
	startTitle := func() string {
		if gradientOn.Get() {
			return locales.GradientStart(cx)
		}
		return locales.BackgroundColor(cx)
	}
	photoRow := row.Row{Title: locales.Photo(cx), Help: []string{locales.PhotoHelp(cx)}, TestID: "photo", Problem: t.photoErr.Get,
		Status: func() string {
			if photo() {
				return locales.PhotoSet(cx)
			}
			return ""
		},
		Control: core.Dynamic(func(cx *core.Scope) core.Node {
			var buttons []core.Node
			if photo() {
				buttons = append(buttons, ui.Button{Text: locales.Remove(cx), Variant: ui.ButtonGhost, Color: ui.ColorsOf(cx).Danger, TestID: "photo-remove",
					OnPress: func() { t.patch(func(d *keyboard.Design) { d.Photo = "" }) }})
			}
			text := locales.ChoosePhoto(cx)
			if photo() {
				text = locales.ReplacePhoto(cx)
			}
			buttons = append(buttons, ui.Button{Text: text, Label: locales.ChoosePhotoLabel(cx), Variant: ui.ButtonSecondary, TestID: "photo-pick", OnPress: t.pickPhoto})
			return core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: buttons}
		})}
	patterns := []ui.Option[int]{{Value: 0, Label: locales.PatternPlain(cx)}, {Value: 1, Label: locales.PatternDots(cx)},
		{Value: 2, Label: locales.PatternGrid(cx)}, {Value: 3, Label: locales.PatternWaves(cx)}}
	return core.View{Style: core.Style{Gap: 16}, Children: []core.Node{
		row.Group{Title: locales.PresetsGroup(cx), TestID: "presets", Rows: []core.Node{presets}},
		row.Group{Title: locales.ColorGroup(cx), TestID: "background-colors", Rows: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				return t.rgbRow(cx, "background-color", startTitle(), func(d keyboard.Design) uint32 { return d.Background }, func(d *keyboard.Design, v uint32) { d.Background = v })
			}),
			switchrow.Row{Title: locales.Gradient(cx), TestID: "gradient", Checked: gradient,
				OnChange: func(on bool) {
					t.patch(func(d *keyboard.Design) {
						d.GradientEnd = nil
						if on {
							d.GradientEnd = keyboard.Color(d.Background)
						}
					})
				}},
			core.Show{When: gradient, Then: func(cx *core.Scope) core.Node {
				return core.View{Children: []core.Node{
					t.rgbRow(cx, "gradient-end", locales.GradientEnd(cx), func(d keyboard.Design) uint32 { return keyboard.Or(d.GradientEnd, d.Background) },
						func(d *keyboard.Design, v uint32) { d.GradientEnd = keyboard.Color(v) }),
					switchrow.Row{Title: locales.GradientHorizontal(cx), TestID: "gradient-horizontal",
						Checked:  func() bool { return keyboard.Or(t.design().GradientHorizontal, false) },
						OnChange: func(on bool) { t.patch(func(d *keyboard.Design) { d.GradientHorizontal = keyboard.Flag(on) }) }},
				}}
			}},
		}},
		row.Group{Title: locales.PhotoGroup(cx), TestID: "photo-group", Rows: []core.Node{
			photoRow,
			core.Show{When: photo, Then: func(cx *core.Scope) core.Node {
				return core.View{Children: []core.Node{
					t.slider("photo-position", locales.PhotoPosition(cx), 0, 1, 0.01, percent, func(d keyboard.Design) float64 { return keyboard.Or(d.PhotoPosition, 0.5) },
						func(d *keyboard.Design, v float64) { d.PhotoPosition = keyboard.Float(v) }),
					t.slider("photo-shade", locales.PhotoShade(cx), 0, 0.8, 0.01, percent, func(d keyboard.Design) float64 { return keyboard.Or(d.PhotoShade, 0.25) },
						func(d *keyboard.Design, v float64) { d.PhotoShade = keyboard.Float(v) }),
				}}
			}},
		}},
		row.Group{Title: locales.PatternGroup(cx), TestID: "pattern-group", Rows: []core.Node{
			selectrow.Row[int]{Title: locales.Pattern(cx), Options: patterns, TestID: "pattern", Value: func() int { return t.design().Pattern },
				OnChange: func(v int) { t.patch(func(d *keyboard.Design) { d.Pattern = v }) }},
			core.Show{When: func() bool { return t.design().Pattern != 0 }, Then: func(cx *core.Scope) core.Node {
				return t.slider("pattern-opacity", locales.PatternStrength(cx), 0, 0.5, 0.01, percent, func(d keyboard.Design) float64 { return keyboard.Or(d.PatternOpacity, 0.15) },
					func(d *keyboard.Design, v float64) { d.PatternOpacity = keyboard.Float(v) })
			}},
		}},
	}}
}

// pickPhoto asks for a photo and makes it the background, compressed as readAndCompressTouchSkinPhoto does.
func (t *keyboardTab) pickPhoto() {
	t.photoErr.Set("")
	t.cx.PickImages(core.PickOptions{MaxDimension: keyboard.PhotoMaxSide, Quality: 0.8}, func(files []core.PickedFile) {
		if len(files) == 0 {
			return
		}
		data := files[0].Data
		var photo string
		rust.Do(t.cx, func(context.Context) error {
			var err error
			photo, err = keyboard.PreparePhoto(data)
			return err
		}, func(err error) {
			if err != nil {
				t.photoErr.Set(locales.PhotoFailed(t.cx))
				return
			}
			t.patch(func(d *keyboard.Design) { d.Photo = photo })
		})
	})
}

func (t *keyboardTab) keysControls(cx *core.Scope) core.Node {
	var shapes, materials []ui.Option[string]
	for _, s := range keyboard.Shapes {
		shapes = append(shapes, ui.Option[string]{Value: s, Label: shapeName(cx, s)})
	}
	for _, m := range keyboard.Materials {
		materials = append(materials, ui.Option[string]{Value: m, Label: materialName(cx, m)})
	}
	or := func(s, def string) string {
		if s == "" {
			return def
		}
		return s
	}
	return core.View{Style: core.Style{Gap: 16}, Children: []core.Node{
		row.Group{Title: locales.ColorGroup(cx), TestID: "key-colors", Rows: []core.Node{
			t.rgbRow(cx, "key-color", locales.KeyColor(cx), func(d keyboard.Design) uint32 { return d.KeyBackground }, func(d *keyboard.Design, v uint32) { d.KeyBackground = v }),
			t.rgbRow(cx, "action-color", locales.ActionColor(cx), func(d keyboard.Design) uint32 { return d.ActionBackground }, func(d *keyboard.Design, v uint32) { d.ActionBackground = v }),
			t.rgbRow(cx, "border-color", locales.BorderColor(cx), func(d keyboard.Design) uint32 { return keyboard.Or(d.CustomBorderColor, d.Accent) },
				func(d *keyboard.Design, v uint32) { d.CustomBorderColor = keyboard.Color(v) }),
		}},
		row.Group{Title: locales.ShapeGroup(cx), TestID: "key-shape", Rows: []core.Node{
			selectrow.Row[string]{Title: locales.KeyShape(cx), Options: shapes, TestID: "shape", Value: func() string { return or(t.design().KeyShape, keyboard.ShapeRounded) },
				OnChange: func(v string) { t.patch(func(d *keyboard.Design) { d.KeyShape = v }) }},
			selectrow.Row[string]{Title: locales.KeyMaterial(cx), Options: materials, TestID: "material", Value: func() string { return or(t.design().KeyMaterial, keyboard.MaterialFlat) },
				OnChange: func(v string) { t.patch(func(d *keyboard.Design) { d.KeyMaterial = v }) }},
			t.slider("key-opacity", locales.KeyOpacity(cx), 0.25, 1, 0.01, percent, func(d keyboard.Design) float64 { return keyboard.Or(d.KeyOpacity, 1) },
				func(d *keyboard.Design, v float64) { d.KeyOpacity = keyboard.Float(v) }),
			t.slider("corner-radius", locales.KeyRadius(cx), 0, 20, 1, func(v float64) string { return strconv.Itoa(int(math.Round(v))) },
				func(d keyboard.Design) float64 { return d.CornerRadius }, func(d *keyboard.Design, v float64) { d.CornerRadius = v }),
			t.slider("border-width", locales.KeyBorder(cx), 0, 2, 0.5, func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) },
				func(d keyboard.Design) float64 { return d.BorderWidth }, func(d *keyboard.Design, v float64) { d.BorderWidth = v }),
			t.slider("shadow", locales.KeyShadow(cx), 0, 0.4, 0.05, percent, func(d keyboard.Design) float64 { return d.Shadow },
				func(d *keyboard.Design, v float64) { d.Shadow = v }),
		}},
	}}
}

func shapeName(cx *core.Scope, s string) string {
	switch s {
	case keyboard.ShapeCapsule:
		return locales.ShapeCapsule(cx)
	case keyboard.ShapeTicket:
		return locales.ShapeTicket(cx)
	case keyboard.ShapePebble:
		return locales.ShapePebble(cx)
	}
	return locales.ShapeRounded(cx)
}

func materialName(cx *core.Scope, m string) string {
	switch m {
	case keyboard.MaterialRaised:
		return locales.MaterialRaised(cx)
	case keyboard.MaterialGlass:
		return locales.MaterialGlass(cx)
	case keyboard.MaterialPaper:
		return locales.MaterialPaper(cx)
	}
	return locales.MaterialFlat(cx)
}

func (t *keyboardTab) textControls(cx *core.Scope) core.Node {
	return core.View{Style: core.Style{Gap: 16}, Children: []core.Node{
		row.Group{Title: locales.TextGroup(cx), TestID: "text-group", Note: func() string {
			if !keyboard.Readable(t.design()) {
				return locales.LowContrast(cx)
			}
			return ""
		}, Rows: []core.Node{
			switchrow.Row{Title: locales.Monospaced(cx), TestID: "monospaced", Checked: func() bool { return t.design().Monospaced },
				OnChange: func(on bool) { t.patch(func(d *keyboard.Design) { d.Monospaced = on }) }},
			t.rgbRow(cx, "key-text", locales.KeyText(cx), func(d keyboard.Design) uint32 { return d.KeyForeground }, func(d *keyboard.Design, v uint32) { d.KeyForeground = v }),
			t.rgbRow(cx, "accent", locales.AccentColor(cx), func(d keyboard.Design) uint32 { return d.Accent }, func(d *keyboard.Design, v uint32) { d.Accent = v }),
		}},
		ui.Button{Text: locales.OptimizeContrast(cx), Variant: ui.ButtonSecondary, TestID: "optimize-contrast",
			OnPress: func() { t.apply(keyboard.OptimizeContrast(core.Untracked(cx, t.design)), true) }},
	}}
}

func (t *keyboardTab) designControls(cx *core.Scope) core.Node {
	templates := core.Dynamic(func(cx *core.Scope) core.Node {
		cat, ok := t.catalog.Get()
		if !ok {
			return core.View{Style: core.Style{Padding: core.All(12)}, Children: []core.Node{ui.Spinner{}}}
		}
		colors := ui.ColorsOf(cx)
		var cells []core.Node
		for i, tpl := range cat.Templates {
			tp := tpl
			cells = append(cells, core.View{Role: core.RoleButton, Accessible: true, Label: locales.TemplateLabel(cx, tp.Title), TestID: "template-" + strconv.Itoa(i),
				OnPress: func(core.PressEvent) { t.apply(tp.Design, true) },
				Style:   core.Style{Gap: 6, Width: core.Pt(150), AlignItems: core.AlignCenter},
				Children: []core.Node{keyboard.Preview{Design: func() keyboard.Design { return tp.Design }, Width: 150},
					ui.Text(tp.Title, 12, ui.Regular, colors.Text)}})
		}
		return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 12, Padding: core.Symmetric(8, 12)}, Children: cells}
	})
	return core.View{Style: core.Style{Gap: 16}, Children: []core.Node{
		row.Group{Title: locales.TemplatesGroup(cx), TestID: "templates", Rows: []core.Node{templates}},
		ui.Button{Text: locales.ResetDesign(cx), Variant: ui.ButtonGhost, Color: ui.ColorsOf(cx).Danger, TestID: "reset-design",
			OnPress: func() {
				def := keyboard.Default()
				if cat, ok := t.catalog.Get(); ok {
					def = cat.Default
				}
				t.apply(def, true)
			}},
	}}
}

// ---- 我的皮肤 ----

func (t *keyboardTab) loadLibrary() {
	t.busy.Set(true)
	var items []keyboard.Saved
	rust.Do(t.cx, func(ctx context.Context) error {
		var err error
		items, err = keyboard.LoadLibrary(ctx, t.client, t.stateRoot)
		return err
	}, func(err error) {
		t.busy.Set(false)
		t.loaded.Set(true)
		if err != nil {
			t.notice.Set(keyboard.LibraryMessage(t.cx, err))
			return
		}
		t.saved.Set(items)
	})
}

// mutate applies one library change, showing success or why it failed; done hears whether it succeeded.
func (t *keyboardTab) mutate(a keyboard.Action, success string, done func(bool)) {
	if t.busy.GetUntracked() {
		return
	}
	t.busy.Set(true)
	var items []keyboard.Saved
	rust.Do(t.cx, func(ctx context.Context) error {
		var err error
		items, err = keyboard.Mutate(ctx, t.client, t.stateRoot, a)
		return err
	}, func(err error) {
		t.busy.Set(false)
		if err != nil {
			t.notice.Set(keyboard.LibraryMessage(t.cx, err))
			done(false)
			return
		}
		t.saved.Set(items)
		t.notice.Set(success)
		done(true)
	})
}

func (t *keyboardTab) beginCreate() {
	t.name.Set(locales.DefaultDesignName(t.cx, strconv.Itoa(len(t.saved.GetUntracked())+1)))
	t.naming.Set(&naming{})
	t.notice.Set("")
}

func (t *keyboardTab) beginRename(item keyboard.Saved) {
	t.name.Set(item.Name)
	t.naming.Set(&naming{id: item.ID})
	t.notice.Set("")
}

// submitName creates the named design (and wears it) or renames a saved one.
func (t *keyboardTab) submitName() {
	n := t.naming.GetUntracked()
	if n == nil {
		return
	}
	name := strings.TrimSpace(t.name.GetUntracked())
	if name == "" {
		t.notice.Set(locales.NameRequired(t.cx))
		return
	}
	if n.id == "" {
		d := core.Untracked(t.cx, t.design)
		t.mutate(keyboard.Action{Operation: keyboard.OpCreate, Name: name, Design: &d}, locales.DesignSaved(t.cx), func(ok bool) {
			if ok {
				t.naming.Set(nil)
				t.category.Set(catMine)
				keyboard.Use(t.st, d)
			}
		})
		return
	}
	t.mutate(keyboard.Action{Operation: keyboard.OpRename, ID: n.id, Name: name}, locales.DesignRenamed(t.cx), func(ok bool) {
		if ok {
			t.naming.Set(nil)
			t.category.Set(catMine)
		}
	})
}

func (t *keyboardTab) nameDialog(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		n := t.naming.Get()
		if n == nil {
			return core.View{}
		}
		title, confirm := locales.SaveDesignTitle(cx), locales.ConfirmSave(cx)
		if n.id != "" {
			title, confirm = locales.RenameTitle(cx), locales.ConfirmRename(cx)
		}
		return ui.Dialog{Open: func() bool { return t.naming.Get() != nil }, Title: title, TestID: "design-name-dialog",
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open && !t.busy.GetUntracked() {
					t.naming.Set(nil)
				}
			},
			Children: []core.Node{ui.Input{Label: locales.DesignName(cx), TestID: "design-name", Value: t.name.Get,
				OnChange: func(v string) { t.name.Set(keyboard.BoundName(v)) }, OnSubmit: func(string) { t.submitName() }}},
			Footer: []core.Node{
				ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "design-name-cancel", Disabled: t.busy.Get, OnPress: func() { t.naming.Set(nil) }},
				ui.Button{Text: confirm, Variant: ui.ButtonPrimary, TestID: "design-name-confirm", OnPress: t.submitName,
					Disabled: func() bool { return t.busy.Get() || strings.TrimSpace(t.name.Get()) == "" }},
			}}
	})
}

func (t *keyboardTab) confirmDialog(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		c := t.confirming.Get()
		if c == nil {
			return core.View{}
		}
		title, label := locales.UpdateQuestion(cx, c.item.Name), locales.ConfirmUpdate(cx)
		variant := ui.ButtonPrimary
		var color func() core.Color
		if c.operation == keyboard.OpDelete {
			title, label, color = locales.DeleteQuestion(cx, c.item.Name), locales.ConfirmDelete(cx), ui.ColorsOf(cx).Danger
		}
		return ui.AlertDialog{Open: func() bool { return t.confirming.Get() != nil }, Title: title, TestID: "design-confirm",
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open && !t.busy.GetUntracked() {
					t.confirming.Set(nil)
				}
			},
			Actions: []ui.AlertAction{
				{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "design-confirm-cancel", OnPress: func() { t.confirming.Set(nil) }},
				{Text: label, Variant: variant, Color: color, TestID: "design-confirm-ok", OnPress: func() {
					item := c.item
					if c.operation == keyboard.OpDelete {
						t.mutate(keyboard.Action{Operation: keyboard.OpDelete, ID: item.ID}, locales.DesignDeleted(cx), func(ok bool) {
							if ok {
								t.confirming.Set(nil)
							}
						})
						return
					}
					d := core.Untracked(cx, t.design)
					t.mutate(keyboard.Action{Operation: keyboard.OpUpdate, ID: item.ID, Design: &d}, locales.DesignUpdated(cx), func(ok bool) {
						if ok {
							t.confirming.Set(nil)
						}
					})
				}},
			}}
	})
}

func (t *keyboardTab) libraryNotice(cx *core.Scope) core.Node {
	return core.Show{When: func() bool { return t.notice.Get() != "" }, Then: func(cx *core.Scope) core.Node {
		text := ui.Textf(t.notice.Get, 12.5, ui.Regular, ui.ColorsOf(cx).Muted)
		text.TestID = "library-notice"
		text.LiveRegion = core.LiveRegionPolite
		return text
	}}
}

func (t *keyboardTab) mineControls(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	list := core.Dynamic(func(cx *core.Scope) core.Node {
		items := t.saved.Get()
		if len(items) == 0 {
			text := locales.LibraryEmpty(cx)
			if !t.loaded.Get() {
				text = locales.LibraryLoading(cx)
			}
			empty := ui.Text(text, 12.5, ui.Regular, colors.Muted)
			empty.TestID = "library-empty"
			return core.View{Style: core.Style{Padding: core.Symmetric(10, 12)}, Children: []core.Node{empty}}
		}
		var cards []core.Node
		for _, it := range items {
			item := it
			apply := core.View{Role: core.RoleButton, Accessible: true, Label: locales.ApplySavedLabel(cx, item.Name), TestID: "saved-" + item.ID,
				OnPress: func(core.PressEvent) {
					t.apply(item.Design, true)
					t.notice.Set(locales.SavedLoaded(cx))
				}, Style: core.Style{Gap: 6},
				Children: []core.Node{keyboard.Preview{Design: func() keyboard.Design { return item.Design }, Width: 180}, ui.Text(item.Name, 13, ui.Medium, colors.Text)}}
			actions := core.View{Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
				ui.Button{Text: locales.Update(cx), Label: locales.UpdateLabel(cx, item.Name), Variant: ui.ButtonGhost, TestID: "saved-" + item.ID + "-update",
					Disabled: t.busy.Get, OnPress: func() { t.confirming.Set(&libraryConfirm{operation: keyboard.OpUpdate, item: item}) }},
				ui.Button{Text: locales.Rename(cx), Label: locales.RenameLabel(cx, item.Name), Variant: ui.ButtonGhost, TestID: "saved-" + item.ID + "-rename",
					Disabled: t.busy.Get, OnPress: func() { t.beginRename(item) }},
				ui.Button{Text: locales.Delete(cx), Label: locales.DeleteLabel(cx, item.Name), Variant: ui.ButtonGhost, Color: colors.Danger, TestID: "saved-" + item.ID + "-delete",
					Disabled: t.busy.Get, OnPress: func() { t.confirming.Set(&libraryConfirm{operation: keyboard.OpDelete, item: item}) }},
			}}
			cards = append(cards, core.View{Style: core.Style{Gap: 6, Padding: core.All(10), CornerRadius: 10, BorderWidth: 1, BorderColor: colors.Border()},
				Children: []core.Node{apply, actions}})
		}
		return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 12, Padding: core.Symmetric(8, 12)}, Children: cards}
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		return row.Group{Title: locales.MineGroup(cx, strconv.Itoa(len(t.saved.Get())), strconv.Itoa(keyboard.LibraryLimit)), TestID: "library", Rows: []core.Node{list}}
	})
}
