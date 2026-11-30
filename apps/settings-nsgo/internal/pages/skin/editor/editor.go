// Package editor is the 制作皮肤 and 键盘皮肤 tabs of the 主题 page. 制作皮肤 is the desktop candidate skin editor of skin/candidate-skin-editor.tsx: a draft started from blank, a built-in theme, a Windows look or a copy of an installed skin, previewed live in both modes and installed through candidate_skin_editor's shared installer, after which it is listed in 本地皮肤. 键盘皮肤 is the touch keyboard skin designer of keyboard/touch-keyboard-skin-editor.tsx (keyboard.go).
package editor

import (
	"context"
	"encoding/base64"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/appearance"
	"msime/settings-nsgo/internal/pages/skin"
	"msime/settings-nsgo/internal/pages/skin/editor/keyboard"
	"msime/settings-nsgo/internal/pages/skin/editor/locales"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/sliderrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
	"msime/settings-nsgo/internal/widgets/textrow"
)

// CreateID is the 制作皮肤 tab's id on the 主题 page.
const CreateID = "create"

// CreateOrder places it after 本地皮肤 and 明暗与配色, as 制作皮肤 follows the local skins in desktop-skin-tabs.ts.
const CreateOrder = 30

// localTab is the 本地皮肤 tab the saved skin is listed in (skin/local).
const localTab = "local"

func init() { skin.RegisterTab(CreateID, CreateOrder, locales.Tab, New, Offered) }

// Offered reports whether the host offers the editor: a desktop whose capabilities say candidate_skin_editor and whose core has the installer.
func Offered(cx *core.Scope) bool {
	c := caps.Use(cx)
	client := rust.Use(cx)
	return !c.Mobile && c.Bool("candidate_skin_editor", false) && client != nil && client.Has("candidate_skin_editor")
}

// Starting points of the 起点 select: blank, theme:<id>, look:<id> and skin:<id>.
const (
	sourceBlank = "blank"
	sourceTheme = "theme:"
	sourceLook  = "look:"
	sourceSkin  = "skin:"
)

// saved is the last save: what was installed, in which slot it belongs, and whether it replaced a skin.
type saved struct {
	id, name, base string
	replaced       bool
}

// confirmation is an open question with its answer's action.
type confirmation struct {
	title, message, label string
	ok                    func()
}

// tab is one showing of the tab.
type tab struct {
	cx     *core.Scope
	st     *prefs.Store
	client *rust.Client
	paths  hostenv.Paths
	sess   *session

	themes  *core.Resource[candidatepreview.Themes]
	catalog *core.Signal[*candidatepreview.Catalog]

	draft    *core.Signal[Draft]
	source   *core.Signal[string]
	starting *core.Signal[bool]
	startErr *core.Signal[string]
	notice   *core.Signal[string]
	mode     *core.Signal[string]
	layout   *core.Signal[string]
	imageErr map[string]*core.Signal[string]
	ownID    *core.Signal[string]
	saving   *core.Signal[bool]
	saveErr  *core.Signal[string]
	saved    *core.Signal[*saved]
	problems *core.Signal[bool]
	confirm  *core.Signal[*confirmation]
	phase    *core.Signal[string]
	timers   []func() bool
}

// New builds the tab.
func New(cx *core.Scope) core.Node {
	st := prefs.Use(cx)
	client := rust.Use(cx)
	if st == nil || client == nil {
		return core.View{}
	}
	sess := sessionFor(st)
	t := &tab{cx: cx, st: st, client: client, paths: hostenv.UsePaths(cx), sess: sess,
		catalog: core.NewSignal[*candidatepreview.Catalog](cx, nil),
		draft:   core.NewSignalFunc(cx, sess.draft, never[Draft]), source: core.NewSignal(cx, sess.source),
		starting: core.NewSignal(cx, false), startErr: core.NewSignal(cx, ""), notice: core.NewSignal(cx, ""),
		mode: core.NewSignal(cx, ModeLight), layout: core.NewSignal(cx, LayoutHorizontal),
		imageErr: map[string]*core.Signal[string]{"background": core.NewSignal(cx, ""), "decoration": core.NewSignal(cx, "")},
		ownID:    core.NewSignal(cx, sess.ownID), saving: core.NewSignal(cx, false), saveErr: core.NewSignal(cx, ""),
		saved: core.NewSignal[*saved](cx, nil), problems: core.NewSignal(cx, false), confirm: core.NewSignal[*confirmation](cx, nil),
		phase: core.NewSignal(cx, "idle")}
	t.themes = core.NewResource(cx, func() (struct{}, bool) { return struct{}{}, true },
		func(ctx context.Context, _ struct{}, _ core.ResourceInfo) (candidatepreview.Themes, error) {
			return candidatepreview.LoadThemes(ctx, client)
		})
	cx.Effect(func() { sess.draft = t.draft.Get() })
	cx.Effect(func() { sess.source = t.source.Get() })
	cx.Effect(func() { sess.ownID = t.ownID.Get() })
	cx.Cleanup(t.stopMotion)
	t.scan()
	return core.Dynamic(func(cx *core.Scope) core.Node {
		themes, ok := t.themes.Get()
		if !ok {
			if t.themes.Err() != nil {
				return ui.Textf(func() string { return locales.ThemesFailed(cx) }, 12, ui.Regular, ui.ColorsOf(cx).Danger)
			}
			return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{ui.Spinner{}}}
		}
		b := Bases{themes: themes}
		return core.View{TestID: "skin-editor", Style: core.Style{Gap: 20}, Children: []core.Node{
			t.previewSection(cx, b), t.startGroup(cx, b), t.basicsGroup(cx, b), t.colorsGroup(cx, b), t.windowGroup(cx),
			t.backgroundGroup(cx), t.decorationGroup(cx), t.motionGroup(cx), t.saveGroup(cx, b), t.confirmation(cx),
		}}
	})
}

// scan reads the skin root: the ids already taken and the skins a copy can start from.
func (t *tab) scan() {
	dir := t.paths.PreferencesDirectory
	var got candidatepreview.Catalog
	rust.Do(t.cx, func(ctx context.Context) error {
		var err error
		got, err = candidatepreview.LoadCatalog(ctx, t.client, dir)
		return err
	}, func(err error) {
		if err == nil {
			t.catalog.Set(&got)
		}
	})
}

func (t *tab) packages() []candidatepreview.Package {
	if c := t.catalog.Get(); c != nil {
		return c.Packages
	}
	return nil
}

// installed maps the installed skins' ids to their names.
func (t *tab) installed() map[string]string {
	out := map[string]string{}
	for _, p := range t.packages() {
		out[p.ID] = p.Name
	}
	return out
}

// taken are the ids in use except the one this edit saved.
func (t *tab) taken() map[string]bool {
	own := t.ownID.GetUntracked()
	out := map[string]bool{}
	for _, p := range core.Untracked(t.cx, t.packages) {
		if p.ID != own {
			out[p.ID] = true
		}
	}
	return out
}

// update changes the draft: the edit is no longer pristine and the last save's outcome no longer applies.
func (t *tab) update(change func(d *Draft)) {
	d := t.draft.GetUntracked().Clone()
	change(&d)
	t.sess.pristine = false
	t.saved.Set(nil)
	t.saveErr.Set("")
	t.draft.Set(d)
}

// load replaces the draft with next, deriving its id from its name unless the id was given.
func (t *tab) load(next Draft, notice string) {
	if !next.IDEdited {
		next.ID = ""
		if name := strings.TrimSpace(next.Name); name != "" {
			next.ID = DeriveID(name, t.taken())
		}
	}
	t.draft.Set(next)
	t.sess.pristine = true
	t.saved.Set(nil)
	t.saveErr.Set("")
	t.problems.Set(false)
	t.ownID.Set("")
	t.notice.Set(notice)
	for _, s := range t.imageErr {
		s.Set("")
	}
}

func (t *tab) ask(c confirmation) { t.confirm.Set(&c) }

// confirmation is the dialog of the open question.
func (t *tab) confirmation(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		c := t.confirm.Get()
		if c == nil {
			return core.View{}
		}
		return ui.AlertDialog{Open: func() bool { return t.confirm.Get() != nil }, TestID: "editor-confirm",
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					t.confirm.Set(nil)
				}
			},
			Title: c.title, Description: c.message,
			Actions: []ui.AlertAction{
				{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "editor-confirm-cancel", OnPress: func() { t.confirm.Set(nil) }},
				{Text: c.label, Variant: ui.ButtonPrimary, Color: ui.ColorsOf(cx).Danger, TestID: "editor-confirm-ok",
					OnPress: func() { t.confirm.Set(nil); c.ok() }},
			}}
	})
}

// ---- 预览 ----

func (t *tab) stopMotion() {
	for _, stop := range t.timers {
		stop()
	}
	t.timers = nil
}

// play runs one round of the motion: exit, then enter, then the selection, as useMotionReplay does.
func (t *tab) play() {
	t.stopMotion()
	if ui.ReduceMotion(t.cx) {
		return
	}
	a := t.draft.GetUntracked().Animation
	steps := []struct {
		phase string
		ms    float64
	}{{"exit", a.DurationMs + 60}, {"enter", a.DurationMs + a.StaggerMs*9 + 120}, {"select", a.DurationMs + 60}}
	elapsed := 0.0
	for _, s := range steps {
		phase := s.phase
		t.timers = append(t.timers, t.cx.AfterFunc(time.Duration(elapsed)*time.Millisecond, func() { t.phase.Set(phase) }))
		elapsed += s.ms
	}
	t.timers = append(t.timers, t.cx.AfterFunc(time.Duration(elapsed)*time.Millisecond, func() { t.phase.Set("idle") }))
}

// motionStyle is the preview card's look in a phase of the replay: where a preset starts or ends, the transition carrying it there over the draft's duration.
func motionStyle(phase string, a Animation) core.Style {
	s := core.Style{Transition: core.Transition{Duration: time.Duration(a.DurationMs) * time.Millisecond}}
	preset := ""
	switch phase {
	case "exit":
		preset = a.Exit
	case "select":
		preset = a.Selection
	}
	switch preset {
	case "fade":
		s.Opacity = core.Alpha(0)
	case "fade_scale":
		s.Opacity = core.Alpha(0)
		s.Transform.Scale = 0.96
	case "slide_up":
		s.Opacity = core.Alpha(0)
		s.Transform.TranslateY = 8
	case "spring":
		s.Transform.Scale = 0.94
	case "glow":
		s.Opacity = core.Alpha(0.55)
	}
	if phase == "select" && preset != "" && preset != "none" {
		s.Opacity = core.Opacity{}
		s.Transform = core.Transform{Scale: 1.03}
	}
	return s
}

// look is the candidate window the draft draws in mode: its palette over the system host colours, its images and geometry, without the 候选窗口 page's radius and opacity, since the preview is the skin itself.
func look(d Draft, mode string, horizontal bool) candidatepreview.Look {
	p := d.Palettes[mode]
	str := func(k string) *string {
		v, ok := p.Colors[k]
		if !ok {
			return nil
		}
		return &v
	}
	detail := func(k string) *string {
		if v, ok := d.Carried.Details[mode][k].(string); ok {
			if c, ok := normalizedColor(v); ok {
				return &c
			}
		}
		return nil
	}
	bar := p.ShowSelectedBar
	palette := &candidatepreview.Palette{Surface: str("surface"), Border: str("border"), Text: str("text"), Number: str("number"),
		Secondary: str("translation"), Accent: str("accent"), Selected: str("selected"), Hover: str("hover"),
		SelectedText: detail("selected_text"), SelectedNumber: detail("selected_number"), ShowSelectedBar: &bar}
	art := &candidatepreview.Art{MinWidth: float32(d.MinWidth), DecorationAlign: "right"}
	if d.CornerRadius != nil {
		r := float32(*d.CornerRadius)
		art.CornerRadius = &r
	}
	if dec := d.Decoration; dec != nil {
		if data, err := base64.StdEncoding.DecodeString(dec.Image.Data); err == nil {
			art.Decoration = &core.ImageSource{Data: data}
			art.DecorationTop, art.DecorationWidth, art.DecorationAlign = float32(dec.TopInset), float32(dec.Width), dec.Align
		}
	}
	if bg := d.Background; bg != nil {
		if data, err := base64.StdEncoding.DecodeString(bg.Image.Data); err == nil {
			art.Background = &core.ImageSource{Data: data}
			art.BackgroundFit, art.BackgroundOpacity = bg.Fit, float32(bg.Opacity)
		}
	}
	count := 6
	if horizontal {
		count = 5
	}
	return candidatepreview.Look{Colors: candidatepreview.Fill(palette, mode == ModeDark), Horizontal: horizontal, Count: count, Preedit: true,
		Brand: true, Art: art, Window: candidatepreview.Window{FontSize: float32(appearance.DefaultFontSize),
			PreeditFontSize: float32(appearance.DefaultPreeditFontSize), ScalePercent: 100, OpacityPercent: 100}}
}

// previewSection is the live preview: the layout to preview, the motion replay and one window per mode.
func (t *tab) previewSection(cx *core.Scope, b Bases) core.Node {
	colors := ui.ColorsOf(cx)
	reduced := ui.ReduceMotion(cx)
	bar := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
		ui.Tabs[string]{Variant: ui.TabsSegmented, Label: locales.PreviewLayout(cx), Value: t.layout.Get, OnChange: t.layout.Set,
			Options: []ui.Option[string]{{Value: LayoutHorizontal, Label: locales.Horizontal(cx), TestID: "preview-horizontal"},
				{Value: LayoutVertical, Label: locales.Vertical(cx), TestID: "preview-vertical"}}},
		core.View{Style: core.Style{FlexGrow: 1}},
		ui.Button{Text: locales.PlayMotion(cx), Variant: ui.ButtonSecondary, TestID: "play-motion", OnPress: t.play,
			Disabled: func() bool { return reduced || !t.draft.Get().Animation.Enabled }},
	}}
	card := func(mode string) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			d := t.draft.Get()
			title := locales.ModeLight(cx)
			if mode == ModeDark {
				title = locales.ModeDark(cx)
			}
			fixed := b.Fixed(d.Base)
			drawn := b.themes.DrawsIn(Drawn(d.Base), mode == ModeDark) && (fixed != "" || slices.Contains(d.Modes, mode))
			label := ui.Text(title, 12, ui.Medium, colors.Muted)
			if !drawn {
				why := locales.PreviewUnchecked(cx, title)
				if fixed != "" {
					why = locales.PreviewFixed(cx, modeName(cx, fixed))
				}
				note := ui.Text(why, 12, ui.Regular, colors.Muted)
				note.TestID = "preview-" + mode + "-unused"
				return core.View{Label: locales.PreviewOf(cx, title), Style: core.Style{Gap: 6, FlexGrow: 1, FlexBasis: core.Pt(0), Padding: core.All(12)},
					Children: []core.Node{label, note}}
			}
			horizontal := t.layout.Get() == LayoutHorizontal
			preview := candidatepreview.Preview{Look: func() candidatepreview.Look { return look(t.draft.Get(), mode, horizontal) },
				Label: locales.PreviewOf(cx, title), TestID: "preview-" + mode}
			stage := core.View{Style: core.Style{AlignItems: core.AlignStart}, StyleFunc: func() core.Style {
				if reduced || !t.draft.Get().Animation.Enabled {
					return core.Style{}
				}
				return motionStyle(t.phase.Get(), t.draft.Get().Animation)
			}, Children: []core.Node{preview}}
			surface := core.RGB(0xF3F4F6)
			if mode == ModeDark {
				surface = core.RGB(0x1B1D22)
			}
			return core.View{Style: core.Style{Gap: 8, FlexGrow: 1, FlexBasis: core.Pt(0), Padding: core.All(12), CornerRadius: 8, Background: surface},
				Children: []core.Node{label, stage}}
		})
	}
	children := []core.Node{bar, core.View{Style: core.Style{Direction: core.Row, Gap: 12, Wrap: core.Wrap}, Children: []core.Node{card(ModeLight), card(ModeDark)}}}
	if reduced {
		children = append(children, core.Show{When: func() bool {
			d := t.draft.Get()
			return d.Animation.Enabled || (d.Decoration != nil && d.Decoration.Motion != "none")
		}, Then: func(cx *core.Scope) core.Node {
			return ui.Text(locales.ReducedMotion(cx), 12, ui.Regular, colors.Muted)
		}})
	}
	return core.View{TestID: "editor-preview", Label: locales.LivePreview(cx), Style: core.Style{Gap: 10}, Children: children}
}

func modeName(cx *core.Scope, mode string) string {
	if mode == ModeDark {
		return locales.ModeDark(cx)
	}
	return locales.ModeLight(cx)
}

// ---- 起点 ----

func (t *tab) sourceOptions(cx *core.Scope, b Bases) []ui.Option[string] {
	opts := []ui.Option[string]{{Value: sourceBlank, Label: locales.SourceBlank(cx)}}
	for _, e := range b.Builtin() {
		opts = append(opts, ui.Option[string]{Value: sourceTheme + e.ID, Label: locales.SourceTheme(cx, e.Title)})
	}
	for _, l := range windowsLooks {
		opts = append(opts, ui.Option[string]{Value: sourceLook + l.ID, Label: locales.SourceLook(cx, l.Title)})
	}
	for _, p := range t.packages() {
		opts = append(opts, ui.Option[string]{Value: sourceSkin + p.ID, Label: locales.SourceSkin(cx, p.Name)})
	}
	return opts
}

func (t *tab) startGroup(cx *core.Scope, b Bases) core.Node {
	control := core.Dynamic(func(cx *core.Scope) core.Node {
		text := locales.Load(cx)
		if t.starting.Get() {
			text = locales.Loading(cx)
		}
		return core.View{Style: core.Style{Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter}, Children: []core.Node{
			ui.Select[string]{Options: t.sourceOptions(cx, b), Value: t.source.Get, OnChange: t.source.Set, Label: locales.StartFrom(cx), TestID: "start-source"},
			ui.Button{Text: text, Variant: ui.ButtonSecondary, TestID: "start-load", Disabled: func() bool { return t.starting.Get() || t.saving.Get() },
				OnPress: func() { t.start(b) }},
		}}
	})
	return row.Group{Title: locales.StartGroup(cx), TestID: "start", Rows: []core.Node{
		row.Row{Title: locales.StartFrom(cx), Help: []string{locales.StartHelp(cx)}, Control: control, TestID: "start-row",
			Problem: t.startErr.Get, Status: t.notice.Get},
	}}
}

// start loads the chosen starting point, asking first when the current edit is unsaved.
func (t *tab) start(b Bases) {
	if t.starting.GetUntracked() {
		return
	}
	if !t.sess.pristine {
		t.ask(confirmation{title: locales.ReplaceStartTitle(t.cx), message: locales.ReplaceStartMessage(t.cx), label: locales.ReplaceStart(t.cx),
			ok: func() { t.startNow(b) }})
		return
	}
	t.startNow(b)
}

func (t *tab) startNow(b Bases) {
	t.startErr.Set("")
	src := t.source.GetUntracked()
	switch {
	case src == sourceBlank:
		t.load(Blank(), "")
		return
	case strings.HasPrefix(src, sourceTheme):
		t.load(b.FromTheme(strings.TrimPrefix(src, sourceTheme)), "")
		return
	}
	t.starting.Set(true)
	if look, ok := strings.CutPrefix(src, sourceLook); ok {
		var scanned Scanned
		rust.Do(t.cx, func(ctx context.Context) error {
			req := map[string]any{"operation": "check", "package_id": "template", "manifest": lookTemplateManifest(look), "files": map[string]string{}}
			return t.client.Call(ctx, "candidate_skin_editor", req, &scanned)
		}, func(err error) {
			t.starting.Set(false)
			if err != nil {
				t.startErr.Set(locales.LookFailed(t.cx))
				return
			}
			next := b.FromSkin(scanned, nil, nil, look)
			next.Name, next.Description = "", ""
			next.Carried.Version, next.Carried.Author, next.Carried.License = "1.0", "", nil
			t.load(next, "")
		})
		return
	}
	id := strings.TrimPrefix(src, sourceSkin)
	cat := t.catalog.GetUntracked()
	if cat == nil {
		t.starting.Set(false)
		t.startErr.Set(locales.SkinFailed(t.cx))
		return
	}
	dir := cat.Directory
	var scanned Scanned
	var decoration, background *Image
	rust.Do(t.cx, func(ctx context.Context) error {
		if err := t.client.Call(ctx, "skin_package", map[string]string{"directory": dir, "id": id}, &scanned); err != nil {
			return err
		}
		read := func(path string) (*Image, error) {
			if path == "" {
				return nil, nil
			}
			data, err := candidatepreview.ReadResource(ctx, t.client, dir, id, path)
			if err != nil {
				return nil, err
			}
			contentType := keyboard.Sniff(data)
			if contentType == "" {
				return nil, nil
			}
			w, h, _ := keyboard.PixelSize(data)
			return &Image{FileName: path, ContentType: contentType, Data: base64.StdEncoding.EncodeToString(data), ByteLength: len(data),
				Width: w, Height: h, Animated: IsAnimated(data, contentType)}, nil
		}
		var err error
		if decoration, err = read(scanned.decorationPath()); err != nil {
			return err
		}
		if scanned.Background != nil {
			if background, err = read(scanned.Background.Image); err != nil {
				return err
			}
		}
		return nil
	}, func(err error) {
		t.starting.Set(false)
		if err != nil {
			t.startErr.Set(locales.SkinFailed(t.cx))
			return
		}
		next := b.FromSkin(scanned, decoration, background, "")
		name := []rune(locales.CopyName(t.cx, scanned.Name))
		if len(name) > 40 {
			name = name[:40]
		}
		next.Name = string(name)
		next.ID = DeriveID(scanned.ID+"-copy", t.taken())
		next.IDEdited = true
		notice := locales.CopyNotice(t.cx)
		if scanned.Canvas {
			notice += locales.CopyCanvas(t.cx)
		}
		t.load(next, notice)
	})
}

// ---- 基本信息 ----

func (t *tab) problemFor(field string, b Bases) func() string {
	return func() string {
		if !t.problems.Get() {
			return ""
		}
		for _, p := range Problems(t.draft.Get(), t.installed(), t.ownID.Get()) {
			if p.Field == field {
				return problemText(t.cx, p)
			}
		}
		return ""
	}
}

func (t *tab) basicsGroup(cx *core.Scope, b Bases) core.Node {
	idCheck := func() IDCheck { return CheckID(t.draft.Get().ID, t.installed(), t.ownID.Get()) }
	name := textrow.Row{Title: locales.Name(cx), Help: []string{locales.NameHelp(cx)}, Placeholder: locales.NamePlaceholder(cx), TestID: "name",
		Value: func() string { return t.draft.Get().Name },
		OnCommit: func(v string) {
			taken := t.taken()
			t.update(func(d *Draft) {
				d.Name = v
				if !d.IDEdited {
					d.ID = ""
					if n := strings.TrimSpace(v); n != "" {
						d.ID = DeriveID(n, taken)
					}
				}
			})
		}}
	idHelp := locales.IdHelpDerived(cx)
	edited := core.NewMemo(cx, func() bool { return t.draft.Get().IDEdited })
	id := core.Dynamic(func(cx *core.Scope) core.Node {
		help := idHelp
		if edited.Get() {
			help = locales.IdHelpEdited(cx)
		}
		return textrow.Row{Title: locales.Id(cx), Help: []string{help}, TestID: "skin-id",
			Value: func() string { return t.draft.Get().ID },
			OnCommit: func(v string) {
				v = strings.TrimSpace(v)
				t.update(func(d *Draft) { d.ID, d.IDEdited = v, v != "" })
			}}
	})
	idStatus := row.Row{TestID: "skin-id-check", Status: func() string {
		c := idCheck()
		if c.Replaces != "" {
			return locales.IdReplaces(cx, t.draft.Get().ID, c.Replaces)
		}
		return ""
	}, Problem: func() string {
		c := idCheck()
		if c.Problem == "" || (t.draft.Get().ID == "" && !t.problems.Get()) {
			return ""
		}
		return problemText(cx, Problem{Field: "id", Code: c.Problem, File: t.draft.Get().ID})
	}}
	description := row.Row{Title: locales.Description(cx), Stacked: true, TestID: "description", Problem: t.problemFor("description", b),
		Control: ui.Input{Multiline: true, Label: locales.DescriptionLabel(cx), TestID: "description-input", Value: func() string { return t.draft.Get().Description },
			OnChange: func(v string) { t.update(func(d *Draft) { d.Description = v }) }}}
	var baseOpts []ui.Option[string]
	for _, e := range b.Builtin() {
		baseOpts = append(baseOpts, ui.Option[string]{Value: e.ID, Label: e.Title})
	}
	for _, l := range windowsLooks {
		baseOpts = append(baseOpts, ui.Option[string]{Value: l.ID, Label: l.Title})
	}
	baseRow := selectrow.Row[string]{Title: locales.Base(cx), Help: []string{locales.BaseHelp(cx)}, Options: baseOpts, TestID: "base",
		Status: func() string { return slotLabel(cx, b, Drawn(t.draft.Get().Base)) },
		Value:  func() string { return t.draft.Get().Base },
		OnChange: func(v string) {
			fixed := b.Fixed(v)
			t.update(func(d *Draft) {
				d.Base = v
				switch {
				case fixed != "":
					d.Modes = []string{fixed}
				case len(d.Modes) == 0:
					d.Modes = []string{ModeLight, ModeDark}
				}
			})
		}}
	checks := func(id string, values []string, label func(string) string, get func(Draft) []string, set func(*Draft, []string), disabled func() bool) core.Node {
		var boxes []core.Node
		for _, v := range values {
			value := v
			boxes = append(boxes, ui.Checkbox{Text: label(value), TestID: id + "-" + value, Disabled: disabled,
				Checked: func() bool { return slices.Contains(get(t.draft.Get()), value) },
				OnChange: func(on bool) {
					t.update(func(d *Draft) {
						var next []string
						for _, x := range values {
							if x == value && on || x != value && slices.Contains(get(*d), x) {
								next = append(next, x)
							}
						}
						set(d, next)
					})
				}})
		}
		return core.View{Style: core.Style{Direction: core.Row, Gap: 12}, Children: boxes}
	}
	layoutLabel := func(v string) string {
		if v == LayoutHorizontal {
			return locales.Horizontal(cx)
		}
		return locales.Vertical(cx)
	}
	layouts := row.Row{Title: locales.Layouts(cx), Help: []string{locales.LayoutsHelp(cx)}, TestID: "layouts", Problem: t.problemFor("layouts", b),
		Control: checks("layout", allLayouts, layoutLabel, func(d Draft) []string { return d.Layouts }, func(d *Draft, v []string) { d.Layouts = v }, nil)}
	fixed := func() string { return b.Fixed(t.draft.Get().Base) }
	modes := row.Row{Title: locales.Modes(cx), Help: []string{locales.ModesHelp(cx)}, TestID: "modes", Problem: t.problemFor("modes", b),
		Status: func() string {
			if f := fixed(); f != "" {
				return locales.ModesFixed(cx, b.Title(t.draft.Get().Base), modeName(cx, f))
			}
			return ""
		},
		Control: checks("mode", allModes, func(v string) string { return modeName(cx, v) },
			func(d Draft) []string {
				if f := b.Fixed(d.Base); f != "" {
					return []string{f}
				}
				return d.Modes
			},
			func(d *Draft, v []string) { d.Modes = v }, func() bool { return fixed() != "" })}
	return row.Group{Title: locales.BasicsGroup(cx), TestID: "basics", Rows: []core.Node{
		name, core.Show{When: func() bool { return t.problemFor("name", b)() != "" }, Then: func(cx *core.Scope) core.Node {
			return row.Row{TestID: "name-check", Problem: t.problemFor("name", b)}
		}},
		id, idStatus, description, baseRow, layouts, modes,
	}}
}

// slotLabel says which mode a skin over base is used in (skinSlotLabel).
func slotLabel(cx *core.Scope, b Bases, base string) string {
	switch b.themes.Slot(base) {
	case ModeLight:
		return locales.SlotLight(cx)
	case ModeDark:
		return locales.SlotDark(cx)
	}
	return locales.SlotBoth(cx)
}

// ---- 配色 ----

// shownMode is the mode whose palette is edited: the chosen one while the skin has it, else its first.
func (t *tab) shownMode(b Bases) string {
	d := t.draft.Get()
	modes := d.Modes
	if f := b.Fixed(d.Base); f != "" {
		modes = []string{f}
	}
	if slices.Contains(modes, t.mode.Get()) {
		return t.mode.Get()
	}
	if len(modes) > 0 {
		return modes[0]
	}
	return ModeLight
}

func (t *tab) colorsGroup(cx *core.Scope, b Bases) core.Node {
	// The rows are rebuilt only when the modes the skin has change, so a colour well stays open while its colour is picked.
	modesKey := core.NewMemo(cx, func() string {
		d := t.draft.Get()
		if f := b.Fixed(d.Base); f != "" {
			return f
		}
		return strings.Join(d.Modes, ",")
	})
	shown := core.NewMemo(cx, func() string { return t.shownMode(b) })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		key := modesKey.Get()
		if key == "" {
			return core.View{}
		}
		var rows []core.Node
		if strings.Contains(key, ",") {
			rows = append(rows, row.Row{Title: locales.EditingMode(cx), Help: []string{locales.EditingModeHelp(cx)}, TestID: "editing-mode",
				Control: ui.Tabs[string]{Variant: ui.TabsSegmented, Label: locales.EditingMode(cx), Value: shown.Get, OnChange: t.mode.Set,
					Options: []ui.Option[string]{{Value: ModeLight, Label: locales.ModeLight(cx), TestID: "editing-light"}, {Value: ModeDark, Label: locales.ModeDark(cx), TestID: "editing-dark"}}}})
		}
		for _, key := range colorKeys {
			rows = append(rows, t.colorRow(cx, shown, key))
		}
		rows = append(rows, switchrow.Row{Title: locales.SelectedBar(cx), Help: []string{locales.SelectedBarHelp(cx)}, TestID: "selected-bar",
			Checked: func() bool { return t.draft.Get().Palettes[shown.Get()].ShowSelectedBar },
			OnChange: func(on bool) {
				mode := shown.GetUntracked()
				t.update(func(d *Draft) { p := d.Palettes[mode].clone(); p.ShowSelectedBar = on; d.Palettes[mode] = p })
			}})
		rows = append(rows, t.contrastRow(cx, shown))
		return row.Group{Title: locales.ColorsGroup(cx), TestID: "colors", Rows: rows}
	})
}

// colorRow edits one colour of the shown mode, alpha included: the main colours are written #RRGGBB or #RRGGBBAA.
func (t *tab) colorRow(cx *core.Scope, shown *core.Memo[string], key string) core.Node {
	value := func() string { return t.draft.Get().Palettes[shown.Get()].Colors[key] }
	parsed := func() core.Color {
		c, _ := candidatepreview.ParseColor(value())
		return c
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		name := locales.ColorTitle(cx, colorName(cx, key), modeName(cx, shown.Get()))
		return row.Row{Title: name, Status: value, TestID: "color-" + key,
			Control: ui.ColorWell{Value: parsed, Label: name, TestID: "color-" + key + "-well",
				OnChange: func(c core.Color) {
					mode := shown.GetUntracked()
					hex := formatColor(c)
					t.update(func(d *Draft) { p := d.Palettes[mode].clone(); p.Colors[key] = hex; d.Palettes[mode] = p })
				}}}
	})
}

// formatColor writes c as #RRGGBB, or #RRGGBBAA when it is translucent.
func formatColor(c core.Color) string {
	r, g, b, a := c.Components()
	ch := func(v float64) string { return strings.ToUpper(hex2(int(math.Round(v * 255)))) }
	out := "#" + ch(r) + ch(g) + ch(b)
	if a < 1 {
		out += ch(a)
	}
	return out
}

func colorName(cx *core.Scope, key string) string {
	switch key {
	case "surface":
		return locales.ColorSurface(cx)
	case "text":
		return locales.ColorText(cx)
	case "number":
		return locales.ColorNumber(cx)
	case "translation":
		return locales.ColorTranslation(cx)
	case "accent":
		return locales.ColorAccent(cx)
	case "selected":
		return locales.ColorSelected(cx)
	case "hover":
		return locales.ColorHover(cx)
	}
	return locales.ColorBorder(cx)
}

// contrastRow states the three texts' contrast on the surface and the selected background of the shown mode.
func (t *tab) contrastRow(cx *core.Scope, shown *core.Memo[string]) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		mode := shown.Get()
		readings := Contrast(t.draft.Get().Palettes[mode], mode)
		low := 0
		for _, r := range readings {
			if !r.OK() {
				low++
			}
		}
		summary := locales.ContrastOK(cx)
		color := colors.Muted
		if low > 0 {
			summary, color = locales.ContrastLow(cx, strconv.Itoa(low)), colors.Danger
		}
		head := ui.Text(summary, 13, ui.Regular, color)
		head.TestID = "contrast-summary"
		lines := []core.Node{head}
		for _, r := range readings {
			value := locales.ContrastRatio(cx, strconv.FormatFloat(r.Ratio, 'f', 1, 64))
			c := colors.Muted
			if !r.OK() {
				value, c = locales.ContrastRatioLow(cx, strconv.FormatFloat(r.Ratio, 'f', 1, 64)), colors.Danger
			}
			lines = append(lines, core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
				ui.Text(locales.ContrastPair(cx, colorName(cx, r.Text), colorName(cx, map[string]string{"surface": "surface", "selected": "selected"}[r.Place])), 12, ui.Regular, colors.Muted),
				core.View{Style: core.Style{FlexGrow: 1}},
				ui.Text(value, 12, ui.Medium, c),
			}})
		}
		return core.View{TestID: "contrast", Label: locales.ContrastLabel(cx, modeName(cx, mode)), Style: core.Style{Gap: 4, Padding: core.Symmetric(8, 12)}, Children: lines}
	})
}

// ---- 窗口 ----

func px(cx *core.Scope) func(float64) string {
	return func(v float64) string { return locales.Pixels(cx, strconv.Itoa(int(math.Round(v)))) }
}

func (t *tab) windowGroup(cx *core.Scope) core.Node {
	return row.Group{Title: locales.WindowGroup(cx), TestID: "window", Rows: []core.Node{
		switchrow.Row{Title: locales.CustomRadius(cx), Help: []string{locales.CustomRadiusHelp(cx)}, TestID: "custom-radius",
			Checked: func() bool { return t.draft.Get().CornerRadius != nil },
			OnChange: func(on bool) {
				t.update(func(d *Draft) {
					d.CornerRadius = nil
					if on {
						r := 8.0
						d.CornerRadius = &r
					}
				})
			}},
		core.Show{When: func() bool { return t.draft.Get().CornerRadius != nil }, Then: func(cx *core.Scope) core.Node {
			return sliderrow.Row{Title: locales.Radius(cx), Min: 0, Max: 32, Step: 1, Format: px(cx), TestID: "radius",
				Value:    func() float64 { return deref64(t.draft.Get().CornerRadius, 8) },
				OnCommit: func(v float64) { t.update(func(d *Draft) { d.CornerRadius = &v }) }}
		}},
		sliderrow.Row{Title: locales.MinWidth(cx), Help: []string{locales.MinWidthHelp(cx)}, Min: 0, Max: 600, Step: 10, Format: px(cx), TestID: "min-width",
			Value:    func() float64 { return math.Min(t.draft.Get().MinWidth, 600) },
			OnCommit: func(v float64) { t.update(func(d *Draft) { d.MinWidth = v }) }},
	}}
}

func deref64(p *float64, def float64) float64 {
	if p == nil {
		return def
	}
	return *p
}

// ---- 图片 ----

// imageRow picks, replaces or removes one image; what is picked stays visible as its name, size and bytes.
func (t *tab) imageRow(cx *core.Scope, slot, label, help string, current func() *Image, remove func(d *Draft)) core.Node {
	status := func() string {
		img := current()
		if img == nil {
			return ""
		}
		s := locales.ImageInfo(cx, img.FileName, strconv.Itoa(img.Width), strconv.Itoa(img.Height), strconv.Itoa((img.ByteLength+1023)/1024))
		if img.Animated {
			s += locales.ImageAnimated(cx)
		}
		return s
	}
	control := core.Dynamic(func(cx *core.Scope) core.Node {
		has := current() != nil
		var buttons []core.Node
		if has {
			buttons = append(buttons, ui.Button{Text: locales.Remove(cx), Label: locales.RemoveLabel(cx, label), Variant: ui.ButtonGhost, TestID: slot + "-remove",
				Disabled: t.saving.Get, OnPress: func() { t.update(remove) }})
		}
		text, aria := locales.PickImage(cx), locales.PickLabel(cx, label)
		if has {
			text, aria = locales.ReplaceImage(cx), locales.ReplaceLabel(cx, label)
		}
		buttons = append(buttons, ui.Button{Text: text, Label: aria, Variant: ui.ButtonSecondary, TestID: slot + "-pick", Disabled: t.saving.Get,
			OnPress: func() { t.pick(slot) }})
		return core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: buttons}
	})
	return row.Row{Title: locales.Image(cx), Help: []string{help}, Status: status, Problem: t.imageErr[slot].Get, Control: control, TestID: slot}
}

// pick asks for an image and reads it into the slot.
func (t *tab) pick(slot string) {
	t.imageErr[slot].Set("")
	t.cx.PickImages(core.PickOptions{}, func(files []core.PickedFile) {
		if len(files) == 0 {
			return
		}
		f := files[0]
		var img Image
		rust.Do(t.cx, func(context.Context) error {
			var err error
			img, err = ReadImage(f.Name, f.Data, int(f.Size.Width), int(f.Size.Height))
			return err
		}, func(err error) {
			if err != nil {
				t.imageErr[slot].Set(imageErrorText(t.cx, err))
				return
			}
			t.update(func(d *Draft) {
				if slot == "background" {
					fit, opacity := "cover", 1.0
					if d.Background != nil {
						fit, opacity = d.Background.Fit, d.Background.Opacity
					}
					d.Background = &Background{Image: img, Fit: fit, Opacity: opacity}
					return
				}
				if d.Decoration != nil {
					d.Decoration.Image = img
					return
				}
				width := 96.0
				if img.Height > 0 {
					if w := math.Round(float64(img.Width) / float64(img.Height) * 40); w > 0 {
						width = w
					}
				}
				d.Decoration = &Decoration{Image: img, TopInset: 24, Width: math.Max(1, math.Min(160, width)), Align: "right", Motion: "none", MotionPeriodMs: 3000}
			})
		})
	})
}

func (t *tab) backgroundGroup(cx *core.Scope) core.Node {
	bg := func() *Background { return t.draft.Get().Background }
	fits := []ui.Option[string]{{Value: "cover", Label: locales.FitCover(cx)}, {Value: "contain", Label: locales.FitContain(cx)}, {Value: "stretch", Label: locales.FitStretch(cx)}}
	return row.Group{Title: locales.BackgroundGroup(cx), TestID: "background-group", Rows: []core.Node{
		t.imageRow(cx, "background", locales.BackgroundName(cx), locales.BackgroundHelp(cx),
			func() *Image {
				if b := bg(); b != nil {
					return &b.Image
				}
				return nil
			}, func(d *Draft) { d.Background = nil }),
		core.Show{When: func() bool { return bg() != nil }, Then: func(cx *core.Scope) core.Node {
			return core.View{Children: []core.Node{
				selectrow.Row[string]{Title: locales.Fit(cx), Options: fits, TestID: "background-fit",
					Value:    func() string { return bg().Fit },
					OnChange: func(v string) { t.update(func(d *Draft) { d.Background.Fit = v }) }},
				sliderrow.Row{Title: locales.Opacity(cx), Min: 0, Max: 100, Step: 1, TestID: "background-opacity",
					Format:   func(v float64) string { return strconv.Itoa(int(math.Round(v))) + "%" },
					Value:    func() float64 { return math.Round(bg().Opacity * 100) },
					OnCommit: func(v float64) { t.update(func(d *Draft) { d.Background.Opacity = v / 100 }) }},
			}}
		}},
	}}
}

func (t *tab) decorationGroup(cx *core.Scope) core.Node {
	dec := func() *Decoration { return t.draft.Get().Decoration }
	aligns := []ui.Option[string]{{Value: "left", Label: locales.AlignLeft(cx)}, {Value: "center", Label: locales.AlignCenter(cx)}, {Value: "right", Label: locales.AlignRight(cx)}}
	var motions []ui.Option[string]
	for _, m := range decorationMotions {
		motions = append(motions, ui.Option[string]{Value: m, Label: motionName(cx, m)})
	}
	return row.Group{Title: locales.DecorationGroup(cx), TestID: "decoration-group", Rows: []core.Node{
		t.imageRow(cx, "decoration", locales.DecorationName(cx), locales.DecorationHelp(cx),
			func() *Image {
				if d := dec(); d != nil {
					return &d.Image
				}
				return nil
			}, func(d *Draft) { d.Decoration = nil }),
		core.Show{When: func() bool { return dec() != nil }, Then: func(cx *core.Scope) core.Node {
			return core.View{Children: []core.Node{
				sliderrow.Row{Title: locales.TopInset(cx), Help: []string{locales.TopInsetHelp(cx)}, Min: 1, Max: 200, Step: 1, Format: px(cx), TestID: "top-inset",
					Value:    func() float64 { return math.Min(dec().TopInset, 200) },
					OnCommit: func(v float64) { t.update(func(d *Draft) { d.Decoration.TopInset = v }) }},
				sliderrow.Row{Title: locales.DecorationWidth(cx), Min: 1, Max: 400, Step: 1, Format: px(cx), TestID: "decoration-width",
					Value:    func() float64 { return math.Min(dec().Width, 400) },
					OnCommit: func(v float64) { t.update(func(d *Draft) { d.Decoration.Width = v }) }},
				selectrow.Row[string]{Title: locales.Align(cx), Options: aligns, TestID: "decoration-align",
					Value:    func() string { return dec().Align },
					OnChange: func(v string) { t.update(func(d *Draft) { d.Decoration.Align = v }) }},
				selectrow.Row[string]{Title: locales.IdleMotion(cx), Help: []string{locales.IdleMotionHelp(cx), locales.SchemaTwo(cx)}, Options: motions, TestID: "decoration-motion",
					Value:    func() string { return dec().Motion },
					OnChange: func(v string) { t.update(func(d *Draft) { d.Decoration.Motion = v }) }},
				core.Show{When: func() bool { return dec() != nil && dec().Motion != "none" }, Then: func(cx *core.Scope) core.Node {
					return sliderrow.Row{Title: locales.MotionPeriod(cx), Min: 1200, Max: 8000, Step: 100, TestID: "motion-period",
						Format:   func(v float64) string { return locales.Seconds(cx, strconv.FormatFloat(v/1000, 'f', 1, 64)) },
						Value:    func() float64 { return dec().MotionPeriodMs },
						OnCommit: func(v float64) { t.update(func(d *Draft) { d.Decoration.MotionPeriodMs = v }) }}
				}},
			}}
		}},
	}}
}

func motionName(cx *core.Scope, m string) string {
	switch m {
	case "float":
		return locales.MotionFloat(cx)
	case "sway":
		return locales.MotionSway(cx)
	case "breathe":
		return locales.MotionBreathe(cx)
	case "bounce":
		return locales.MotionBounce(cx)
	}
	return locales.MotionStill(cx)
}

func presetName(cx *core.Scope, p string) string {
	switch p {
	case "fade":
		return locales.PresetFade(cx)
	case "fade_scale":
		return locales.PresetFadeScale(cx)
	case "slide_up":
		return locales.PresetSlideUp(cx)
	case "spring":
		return locales.PresetSpring(cx)
	case "glow":
		return locales.PresetGlow(cx)
	}
	return locales.PresetNone(cx)
}

func (t *tab) motionGroup(cx *core.Scope) core.Node {
	var presets []ui.Option[string]
	for _, p := range animationPresets {
		presets = append(presets, ui.Option[string]{Value: p, Label: presetName(cx, p)})
	}
	enabled := func() bool { return t.draft.Get().Animation.Enabled }
	presetRow := func(key, title string, get func(Animation) string, set func(*Animation, string)) core.Node {
		return selectrow.Row[string]{Title: title, Options: presets, TestID: "motion-" + key,
			Value:    func() string { return get(t.draft.Get().Animation) },
			OnChange: func(v string) { t.update(func(d *Draft) { set(&d.Animation, v) }) }}
	}
	ms := func(v float64) string { return locales.Milliseconds(cx, strconv.Itoa(int(math.Round(v)))) }
	return row.Group{Title: locales.MotionGroup(cx), TestID: "motion", Rows: []core.Node{
		switchrow.Row{Title: locales.MotionEnabled(cx), Help: []string{locales.MotionEnabledHelp(cx), locales.SchemaTwo(cx)}, TestID: "motion-enabled",
			Checked: enabled,
			OnChange: func(on bool) {
				t.update(func(d *Draft) {
					if on {
						a := lively
						if d.Animation.Enter != "" {
							a.Enter, a.Exit, a.Selection = d.Animation.Enter, d.Animation.Exit, d.Animation.Selection
							a.DurationMs, a.StaggerMs = d.Animation.DurationMs, d.Animation.StaggerMs
						}
						a.Enabled = true
						d.Animation = a
						return
					}
					d.Animation.Enabled = false
				})
			}},
		core.Show{When: enabled, Then: func(cx *core.Scope) core.Node {
			return core.View{Children: []core.Node{
				presetRow("enter", locales.MotionEnter(cx), func(a Animation) string { return a.Enter }, func(a *Animation, v string) { a.Enter = v }),
				presetRow("exit", locales.MotionExit(cx), func(a Animation) string { return a.Exit }, func(a *Animation, v string) { a.Exit = v }),
				presetRow("selection", locales.MotionSelection(cx), func(a Animation) string { return a.Selection }, func(a *Animation, v string) { a.Selection = v }),
				sliderrow.Row{Title: locales.Duration(cx), Min: 40, Max: 600, Step: 10, Format: ms, TestID: "duration",
					Value:    func() float64 { return t.draft.Get().Animation.DurationMs },
					OnCommit: func(v float64) { t.update(func(d *Draft) { d.Animation.DurationMs = v }) }},
				sliderrow.Row{Title: locales.Stagger(cx), Help: []string{locales.StaggerHelp(cx)}, Min: 0, Max: 80, Step: 1, Format: ms, TestID: "stagger",
					Value:    func() float64 { return t.draft.Get().Animation.StaggerMs },
					OnCommit: func(v float64) { t.update(func(d *Draft) { d.Animation.StaggerMs = v }) }},
			}}
		}},
	}}
}

// ---- 保存 ----

// inUse reports whether skin id sits in a slot of the selected custom theme.
func (t *tab) inUse(id string) bool {
	if prefs.String(t.st, "global_theme", candidatepreview.ThemeSystem)() != candidatepreview.ThemeCustom {
		return false
	}
	custom, _ := t.st.Get("custom_theme").(map[string]any)
	light, _ := custom[candidatepreview.CustomCandidateSkin].(string)
	dark, _ := custom[candidatepreview.CustomCandidateSkinDk].(string)
	return light == id || dark == id
}

// use puts the saved skin in the slot of its base and selects the custom theme, as the 本地皮肤 card's switch does.
func (t *tab) use(b Bases, s *saved) {
	custom, _ := t.st.Get("custom_theme").(map[string]any)
	packages := core.Untracked(t.cx, t.packages)
	slotOf := func(id string) (string, bool) {
		for _, p := range packages {
			if p.ID == id {
				return b.themes.Slot(p.Base), true
			}
		}
		return "", false
	}
	t.st.SetMany(map[string]any{"global_theme": candidatepreview.ThemeCustom, "custom_theme": b.themes.ApplySkin(custom, s.id, s.base, slotOf)})
}

func (t *tab) saveGroup(cx *core.Scope, b Bases) core.Node {
	colors := ui.ColorsOf(cx)
	problems := core.Dynamic(func(cx *core.Scope) core.Node {
		if !t.problems.Get() {
			return core.View{}
		}
		list := Problems(t.draft.Get(), t.installed(), t.ownID.Get())
		if len(list) == 0 {
			return core.View{}
		}
		lines := []core.Node{ui.Text(locales.ProblemsTitle(cx), 13, ui.Regular, colors.Danger)}
		for _, p := range list {
			lines = append(lines, ui.Text("· "+problemText(cx, p), 12.5, ui.Regular, colors.Danger))
		}
		return core.View{TestID: "save-problems", Role: core.RoleAlert, Style: core.Style{Gap: 2}, Children: lines}
	})
	status := core.Dynamic(func(cx *core.Scope) core.Node {
		var nodes []core.Node
		if e := t.saveErr.Get(); e != "" {
			text := ui.Text(e, 12.5, ui.Regular, colors.Danger)
			text.TestID = "save-error"
			nodes = append(nodes, text)
		}
		if s := t.saved.Get(); s != nil {
			msg := locales.Saved(cx, s.name)
			if s.replaced {
				msg = locales.Replaced(cx, s.name)
			}
			if t.inUse(s.id) {
				msg += locales.SavedInUse(cx, slotLabel(cx, b, s.base))
			}
			text := ui.Text(msg, 12.5, ui.Regular, colors.Muted)
			text.TestID = "save-notice"
			nodes = append(nodes, text)
		}
		return core.View{Style: core.Style{Gap: 4}, Children: nodes}
	})
	buttons := core.Dynamic(func(cx *core.Scope) core.Node {
		text := locales.Save(cx)
		switch {
		case t.saving.Get():
			text = locales.Saving(cx)
		case t.ownID.Get() != "" && t.draft.Get().ID == t.ownID.Get():
			text = locales.SaveChanges(cx)
		}
		nodes := []core.Node{ui.Button{Text: text, Variant: ui.ButtonPrimary, TestID: "save", Disabled: t.saving.Get, OnPress: func() { t.save(b, false) }}}
		if s := t.saved.Get(); s != nil {
			if !t.inUse(s.id) {
				nodes = append(nodes, ui.Button{Text: locales.UseNow(cx), Variant: ui.ButtonSecondary, TestID: "use-now", OnPress: func() { t.use(b, s) }})
			}
			if show := shell.TabSwitch(cx, localTab); show != nil {
				nodes = append(nodes, ui.Button{Text: locales.ShowLocal(cx), Variant: ui.ButtonSecondary, TestID: "show-local", OnPress: show})
			}
		}
		return core.View{Style: core.Style{Direction: core.Row, Gap: 8, Wrap: core.Wrap}, Children: nodes}
	})
	return row.Group{Title: locales.SaveGroup(cx), TestID: "save-group", Rows: []core.Node{
		core.View{Style: core.Style{Gap: 8, Padding: core.Symmetric(10, 12)}, Children: []core.Node{problems, status, buttons}},
	}}
}

// Request is candidate_skin_editor's package: the folder name, skin.toml and every image by package path in standard base64.
type Request struct {
	PackageID string            `json:"package_id"`
	Manifest  string            `json:"manifest"`
	Files     map[string]string `json:"files"`
}

// BuildPackage draws the draft's preview (PNG, or JPEG past 256 KB), writes the manifest naming it and adds the background and decoration (buildCandidateSkinPackage).
func BuildPackage(d Draft) (Request, error) {
	png, err := RenderPreview(DraftPreview(d))
	if err != nil {
		return Request{}, err
	}
	name := "preview.png"
	if len(png) > 1 && png[0] == 0xFF && png[1] == 0xD8 {
		name = "preview.jpg"
	}
	files := map[string]string{name: base64.StdEncoding.EncodeToString(png)}
	for _, f := range d.Images() {
		files[f.Path] = f.Image.Data
	}
	return Request{PackageID: d.ID, Manifest: d.Manifest(name), Files: files}, nil
}

// save installs the draft, asking before it replaces an installed skin of the same id that is not this edit's own.
func (t *tab) save(b Bases, replace bool) {
	if t.saving.GetUntracked() {
		return
	}
	d := t.draft.GetUntracked()
	if len(Problems(d, core.Untracked(t.cx, t.installed), t.ownID.GetUntracked())) > 0 {
		t.problems.Set(true)
		return
	}
	cat := t.catalog.GetUntracked()
	if cat == nil {
		t.saveErr.Set(saveMessage(t.cx, "storage", ""))
		return
	}
	dir := cat.Directory
	t.saving.Set(true)
	t.saveErr.Set("")
	own := t.ownID.GetUntracked()
	var created struct {
		ID       string `json:"id"`
		Replaced bool   `json:"replaced"`
	}
	rust.Do(t.cx, func(ctx context.Context) error {
		req, err := BuildPackage(d)
		if err != nil {
			return &rust.Error{Code: "preview_failed"}
		}
		return t.client.Call(ctx, "candidate_skin_editor", map[string]any{"operation": "create", "directory": dir, "package_id": req.PackageID,
			"manifest": req.Manifest, "files": req.Files, "replace": replace || d.ID == own}, &created)
	}, func(err error) {
		t.saving.Set(false)
		if err == nil {
			t.ownID.Set(created.ID)
			t.saved.Set(&saved{id: created.ID, name: strings.TrimSpace(d.Name), base: Drawn(d.Base), replaced: created.Replaced})
			t.sess.pristine = true
			t.scan()
			return
		}
		code, detail := keyboard.Code(err), ""
		if e, ok := err.(*rust.Error); ok {
			detail = e.String("detail")
		}
		if code == "candidate_skin_exists" && !replace {
			existing := core.Untracked(t.cx, t.installed)[d.ID]
			t.ask(confirmation{title: locales.ReplaceTitle(t.cx), message: replaceMessage(t.cx, d.ID, existing), label: locales.ReplaceConfirm(t.cx),
				ok: func() { t.save(b, true) }})
			return
		}
		t.saveErr.Set(saveMessage(t.cx, code, detail))
	})
}

func replaceMessage(cx *core.Scope, id, existing string) string {
	if existing != "" {
		return locales.ReplaceMessageNamed(cx, id, existing)
	}
	return locales.ReplaceMessage(cx, id)
}

// ---- 措辞 ----

func problemText(cx *core.Scope, p Problem) string {
	switch p.Code {
	case ProblemIDEmpty:
		return locales.ProblemIDEmpty(cx)
	case ProblemIDLong:
		return locales.ProblemIDLong(cx)
	case ProblemIDChars:
		return locales.ProblemIDChars(cx)
	case ProblemIDReserved:
		return locales.ProblemIDReserved(cx, p.File)
	case ProblemNameEmpty:
		return locales.ProblemNameEmpty(cx)
	case ProblemNameLong:
		return locales.ProblemNameLong(cx)
	case ProblemDescription:
		return locales.ProblemDescription(cx)
	case ProblemLayouts:
		return locales.ProblemLayouts(cx)
	case ProblemModes:
		return locales.ProblemModes(cx)
	case ProblemImageLarge:
		return locales.ProblemImageLarge(cx, p.File)
	case ProblemImageSide:
		return locales.ProblemImageSide(cx, p.File)
	}
	return locales.ProblemImagesTotal(cx)
}

func imageErrorText(cx *core.Scope, err error) string {
	if e, ok := err.(ImageError); ok {
		switch e.Code {
		case ImageUnsupported:
			return locales.ImageUnsupported(cx)
		case ImageUndecodable:
			return locales.ImageUndecodable(cx)
		case ImageAnimatedTooBig:
			return locales.ImageAnimatedTooLarge(cx)
		case ImageCannotShrink:
			return locales.ImageCannotShrink(cx)
		case ImageStillTooLarge:
			return locales.ImageStillTooLarge(cx)
		}
	}
	return locales.ImageFailed(cx)
}

// reasons turn the catalog loader's reasons (catalog::load) into sentences one can act on; an unknown reason is shown inside the generic one so the specific problem is not lost.
var reasons = []struct {
	match func(string) bool
	text  func(*core.Scope) string
}{
	{eq("name has invalid length"), locales.ReasonName},
	{eq("description has invalid length"), locales.ReasonDescription},
	{func(r string) bool { return r == "invalid supports" || r == "missing supports" }, locales.ReasonSupports},
	{eq("invalid min_width_dip"), locales.ReasonMinWidth},
	{eq("invalid corner_radius_dip"), locales.ReasonRadius},
	{eq("invalid decoration"), locales.ReasonDecoration},
	{has("decoration motion"), locales.ReasonDecorationMotion},
	{eq("invalid background"), locales.ReasonBackground},
	{func(r string) bool {
		return strings.Contains(r, "candidate colors") || strings.Contains(r, "candidate color exceeds")
	}, locales.ReasonColors},
	{func(r string) bool { return strings.HasPrefix(r, "invalid animation") }, locales.ReasonAnimation},
	{eq("image dimensions exceed limits"), locales.ReasonDimensions},
	{eq("animated image has too many frames"), locales.ReasonFrames},
	{func(r string) bool { return r == "image is too large" || r == "image is unavailable" }, locales.ReasonImage},
	{func(r string) bool { return r == "invalid skin id" || r == "manifest id does not match folder" }, locales.ReasonID},
}

func eq(s string) func(string) bool  { return func(r string) bool { return r == s } }
func has(s string) func(string) bool { return func(r string) bool { return strings.Contains(r, s) } }

// ReasonMessage words a loader reason (manifestReasonMessage).
func ReasonMessage(cx *core.Scope, reason string) string {
	for _, r := range reasons {
		if r.match(reason) {
			return r.text(cx)
		}
	}
	return locales.ReasonUnknown(cx, reason)
}

// saveMessage words a failed save by the host's code and, for a manifest that did not load, its reason (candidateSkinSaveMessage).
func saveMessage(cx *core.Scope, code, detail string) string {
	switch code {
	case "candidate_skin_id":
		return locales.SaveID(cx)
	case "candidate_skin_package":
		if detail != "" {
			return locales.SavePackageDetail(cx, ReasonMessage(cx, detail))
		}
		return locales.SavePackage(cx)
	case "candidate_skin_file_type":
		return locales.SaveFileType(cx)
	case "candidate_skin_file_path":
		return locales.SaveFilePath(cx)
	case "candidate_skin_too_large":
		return locales.SaveTooLarge(cx)
	case "candidate_skin_image_invalid":
		return locales.SaveImageInvalid(cx)
	case "candidate_skin_exists":
		return locales.SaveExists(cx)
	case "storage":
		return locales.SaveStorage(cx)
	case "preview_failed":
		return locales.SavePreview(cx)
	}
	return locales.SaveFailed(cx)
}

// never treats every new value as a change: the drafts and lists the tabs hold are replaced, never mutated, so comparing them would only cost time.
func never[T any](T, T) bool { return false }
