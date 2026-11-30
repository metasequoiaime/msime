// Package skins is the 皮肤 tab of the 社区 page. On phones it is the keyboard skin gallery of community/community-skins.tsx: browse by category and search, download a skin into a trial that keeps or restores the previous one, rate, report or block, and publish a design saved in 我的皮肤. On macOS, whose community page has no resource gallery, it holds the candidate window skins instead, the same gallery as the 主题 page's 社区皮肤 tab (CommunityPage picks the gallery the host has).
package skins

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/community"
	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/pages/community/skins/locales"
	skincommunity "msime/settings-nsgo/internal/pages/skin/community"
	"msime/settings-nsgo/internal/pages/skin/editor/keyboard"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the tab's id on the 社区 page.
const ID = "skins"

// Order places it first, as the community page opens on its 皮肤 category.
const Order = 10

func init() { community.RegisterTab(ID, Order, locales.Tab, New, Offered) }

// Offered reports whether the community page has a skin gallery (CommunityPage): the phones' keyboard skins, and on desktops the candidate window skins only where the page has no resource gallery to open on (macOS); Windows and Linux open on their resources and browse candidate skins on the 主题 page.
func Offered(cx *core.Scope) bool {
	client := rust.Use(cx)
	if client == nil || !client.Has("community") {
		return false
	}
	c := caps.Use(cx)
	return c.Mobile || c.Platform == hostenv.PlatformMacOS
}

// New builds the tab: the keyboard skin gallery on phones, the candidate skin gallery on desktops.
func New(cx *core.Scope) core.Node {
	if !caps.Use(cx).Mobile {
		return skincommunity.Gallery(cx)
	}
	return Keyboard(cx)
}

// Skin is one keyboard skin entry (CommunitySkin).
type Skin struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Author        string          `json:"author"`
	Design        keyboard.Design `json:"design"`
	Downloads     int             `json:"downloads"`
	RatingCount   int             `json:"rating_count"`
	RatingAverage float64         `json:"rating_average"`
	Owned         bool            `json:"owned"`
	MyRating      int             `json:"my_rating"`
	Moderation    string          `json:"moderation"`
	Category      string          `json:"category"`
}

// ItemID implements kit.Item.
func (s Skin) ItemID() string { return s.ID }

// Trial is a downloaded skin being worn until it is kept or the previous one comes back.
type Trial struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type gallery struct {
	cx        *core.Scope
	st        *prefs.Store
	rust      *rust.Client
	where     kit.Where
	stateRoot string
	mobile    bool
	contribs  bool

	g           *kit.Gallery[Skin]
	trial       *core.Signal[*Trial]
	publishOpen *core.Signal[bool]
}

func (v *gallery) call(ctx context.Context, action map[string]any, out any) error {
	return kit.Call(ctx, v.rust, v.where, action, out)
}

// Keyboard is the keyboard skin gallery.
func Keyboard(cx *core.Scope) core.Node {
	client := rust.Use(cx)
	st := prefs.Use(cx)
	if client == nil || st == nil {
		return core.View{}
	}
	c := caps.Use(cx)
	paths := hostenv.UsePaths(cx)
	v := &gallery{cx: cx, st: st, rust: client, stateRoot: keyboard.StateRoot(paths), mobile: c.Mobile, contribs: c.Bool("community_contribution", true),
		trial: core.NewSignal[*Trial](cx, nil), publishOpen: core.NewSignal(cx, false)}
	v.where = kit.WhereOf(paths)
	v.where.StateRoot = v.stateRoot
	src := kit.Source[Skin]{
		List: func(ctx context.Context, offset int, search string, mine bool, category string) (kit.Page[Skin], error) {
			action := map[string]any{"operation": "keyboard_skin_list", "offset": offset, "search": search, "mine": mine}
			if category != "" {
				action["category"] = category
			}
			var page struct {
				Skins   []Skin `json:"skins"`
				HasMore bool   `json:"has_more"`
			}
			err := v.call(ctx, action, &page)
			return kit.Page[Skin]{Items: page.Skins, HasMore: page.HasMore}, err
		},
		Detail: func(ctx context.Context, id string) (Skin, error) {
			var s Skin
			err := v.call(ctx, map[string]any{"operation": "keyboard_skin_detail", "id": id}, &s)
			return s, err
		},
		Rate: func(ctx context.Context, id string, stars int) error {
			return v.call(ctx, map[string]any{"operation": "keyboard_skin_rate", "id": id, "stars": stars}, nil)
		},
		Unpublish: func(ctx context.Context, id string) error {
			return v.call(ctx, map[string]any{"operation": "keyboard_skin_unpublish", "id": id}, nil)
		},
		Message: kit.KeyboardSkinMessage,
	}
	if v.contribs {
		src.Report = func(ctx context.Context, id, reason, detail string) error {
			action := map[string]any{"operation": "report", "kind": kit.KindKeyboardSkins, "id": id, "reason": reason}
			if detail != "" {
				action["detail"] = detail
			}
			return v.call(ctx, action, nil)
		}
	}
	v.g = kit.NewGallery(cx, src, false)
	// Leaving with a trial running puts the previous skin back.
	cx.Cleanup(func() {
		if t := v.trial.GetUntracked(); t != nil {
			go v.finishNow(t.ID, false)
		}
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if sel := v.g.Selected.Get(); sel != nil {
			return v.detail(cx, *sel)
		}
		return v.list(cx)
	})
}

// finishNow ends a trial off the graph goroutine, keeping the design or restoring the previous skin.
func (v *gallery) finishNow(id string, keep bool) error {
	return v.rust.Call(context.Background(), "keyboard_skin_trial", map[string]any{"directory": v.stateRoot,
		"action": map[string]any{"operation": "finish", "id": id, "keep": keep}}, nil)
}

func (v *gallery) list(cx *core.Scope) core.Node {
	g := v.g
	colors := ui.ColorsOf(cx)
	title := func() string {
		if g.Mine.Get() {
			return locales.MineTitle(cx)
		}
		return locales.Title(cx)
	}
	help := func() string {
		if g.Mine.Get() {
			return locales.MineNote(cx)
		}
		return locales.Note(cx)
	}
	heading := core.Dynamic(func(cx *core.Scope) core.Node {
		t := ui.Text(title(), 18, ui.Medium, colors.Text)
		t.Role = core.RoleHeader
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
			t, row.Help{Title: title(), Paragraphs: []string{help()}, TestID: "gallery-help"}}}
	})
	tools := []core.Node{kit.Scope(cx, locales.Scope(cx), locales.ScopeAll(cx), locales.ScopeMine(cx), g.Mine.Get, g.ChangeMine, "scope"),
		core.View{Style: core.Style{FlexGrow: 1}}}
	if v.contribs {
		tools = append(tools, ui.Button{Text: locales.PublishOpen(cx), Variant: ui.ButtonPrimary, TestID: "publish-open", OnPress: func() { v.publishOpen.Set(true) }})
	}
	shown := func() []Skin {
		var out []Skin
		for _, s := range g.Items.Get() {
			if !g.Mine.Get() || s.Owned {
				out = append(out, s)
			}
		}
		return out
	}
	empty := func() string {
		if g.ListBusy.Get() || len(shown()) > 0 {
			return ""
		}
		switch {
		case g.Mine.Get() && g.HasMore.Get():
			return locales.EmptyMinePage(cx)
		case g.Mine.Get():
			return locales.EmptyMine(cx)
		}
		return locales.Empty(cx)
	}
	return core.View{TestID: "keyboard-gallery", Style: core.Style{Gap: 14}, Children: []core.Node{
		heading,
		kit.SearchField(cx, locales.Search(cx), g.Search, func(q string) { g.RequestList(q, false) }, "gallery-search"),
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, AlignItems: core.AlignCenter}, Children: tools},
		kit.CategoryFilter(cx, locales.CategoryFilter(cx), g.Category.Get, g.ChangeCategory, "category"),
		kit.Feedback(cx, g.Error.Get, g.SignIn.Get, "gallery-error"),
		kit.Text(cx, g.Notice.Get, "gallery-notice", false),
		kit.Text(cx, empty, "gallery-empty", false),
		core.Dynamic(func(cx *core.Scope) core.Node {
			var cards []core.Node
			for _, s := range shown() {
				cards = append(cards, v.card(cx, s))
			}
			return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 12}, Children: cards}
		}),
		kit.LoadMore(cx, g.HasMore.Get, g.ListBusy.Get, locales.Loading(cx), func() { g.RequestList("", true) }, "load-more"),
		core.Dynamic(v.publishDialog),
	}}
}

func authorLine(cx *core.Scope, s Skin) string {
	var parts []string
	if l := kit.CategoryLabel(cx, s.Category); l != "" {
		parts = append(parts, l)
	}
	who := s.Author
	if s.Owned {
		who = locales.Mine(cx)
		if s.Moderation == "removed" {
			who += locales.RemovedSuffix(cx)
		}
	}
	return strings.Join(append(parts, who), " · ")
}

func (v *gallery) card(cx *core.Scope, s Skin) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Role: core.RoleButton, Accessible: true, Label: locales.OpenLabel(cx, s.Name), TestID: "skin-" + s.ID,
		OnPress: func(core.PressEvent) { v.g.Open(s) },
		Style:   core.Style{Width: core.Pt(200), Gap: 6, Padding: core.All(10), CornerRadius: 10, BorderWidth: 1, BorderColor: colors.Border()},
		Children: []core.Node{
			keyboard.Preview{Design: func() keyboard.Design { return s.Design }},
			ui.Text(s.Name, 14, ui.Medium, colors.Text),
			ui.Text(authorLine(cx, s), 12, ui.Regular, colors.Muted),
			ui.Text("↓ "+kit.Number(s.Downloads)+"  ☆ "+kit.Rating(cx, s.RatingCount, s.RatingAverage), 12, ui.Regular, colors.Muted),
		}}
}

// download downloads the open skin, starts its trial and keeps it in 我的皮肤, all in one host step; the trial is what remembers the skin it replaced.
func (v *gallery) download() {
	sel := v.g.Selected.GetUntracked()
	if sel == nil {
		return
	}
	target := *sel
	var result struct {
		Skin  keyboard.Saved `json:"skin"`
		Trial Trial          `json:"trial"`
	}
	v.g.Run(func(ctx context.Context) error {
		return v.call(ctx, map[string]any{"operation": "keyboard_skin_install", "id": target.ID, "name": target.Name}, &result)
	}, func() {
		updated := target
		updated.Design = result.Skin.Design
		v.g.Selected.Set(&updated)
		trial := result.Trial
		v.trial.Set(&trial)
		v.g.Notice.Set(locales.TrialStarted(v.cx))
		v.st.Reload()
	}, kit.ActionOptions{ClearNotice: true})
}

// finish ends the trial, keeping the skin or restoring the one before.
func (v *gallery) finish(keep bool) {
	t := v.trial.GetUntracked()
	if t == nil {
		return
	}
	id := t.ID
	v.g.Run(func(context.Context) error { return v.finishNow(id, keep) }, func() {
		v.trial.Set(nil)
		if keep {
			v.g.Notice.Set(locales.Kept(v.cx))
		} else {
			v.g.Notice.Set(locales.Restored(v.cx))
		}
		v.st.Reload()
	}, kit.ActionOptions{})
}

// closeDetail goes back to the list, restoring the previous skin first while a trial runs.
func (v *gallery) closeDetail() {
	if v.g.ActionBusy.GetUntracked() {
		return
	}
	t := v.trial.GetUntracked()
	if t == nil {
		v.g.CloseDetail()
		return
	}
	id := t.ID
	v.g.Run(func(context.Context) error { return v.finishNow(id, false) }, func() {
		v.trial.Set(nil)
		v.st.Reload()
		v.g.CloseDetail()
	}, kit.ActionOptions{})
}

func (v *gallery) detail(cx *core.Scope, s Skin) core.Node {
	g := v.g
	busy := func() bool { return g.ActionBusy.Get() || g.DetailBusy.Get() }
	var note []string
	for _, p := range []string{kit.CategoryLabel(cx, s.Category), s.Author} {
		if p != "" {
			note = append(note, p)
		}
	}
	nodes := []core.Node{
		kit.Back(cx, g.ActionBusy.Get, v.closeDetail),
		keyboard.Preview{Design: func() keyboard.Design { return s.Design }, Label: locales.PreviewOf(cx, s.Name), TestID: "detail-preview"},
		kit.Detail{Title: s.Name, Note: strings.Join(note, " · "), Description: s.Description, Owned: s.Owned, Removed: s.Moderation == "removed",
			Downloads: s.Downloads, RatingCount: s.RatingCount, RatingAverage: s.RatingAverage, MyRating: s.MyRating}.Head(cx),
		core.Show{When: g.DetailBusy.Get, Then: func(cx *core.Scope) core.Node {
			return ui.Text(locales.DetailLoading(cx), 12, ui.Regular, ui.ColorsOf(cx).Muted)
		}},
		kit.Text(cx, g.Notice.Get, "detail-notice", false),
		kit.Feedback(cx, g.Error.Get, g.SignIn.Get, "detail-error"),
		core.Dynamic(func(cx *core.Scope) core.Node {
			t := v.trial.Get()
			if t == nil {
				return ui.Button{Text: locales.Download(cx), Variant: ui.ButtonPrimary, TestID: "download", Disabled: busy, OnPress: v.download}
			}
			return core.View{Label: locales.TrialLabel(cx), Style: core.Style{Gap: 6}, Children: []core.Node{
				ui.Text(locales.Trying(cx, t.Name), 12.5, ui.Regular, ui.ColorsOf(cx).Muted),
				core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
					ui.Button{Text: locales.Restore(cx), Variant: ui.ButtonSecondary, TestID: "trial-restore", Disabled: g.ActionBusy.Get, OnPress: func() { v.finish(false) }},
					ui.Button{Text: locales.Keep(cx), Variant: ui.ButtonPrimary, TestID: "trial-keep", Disabled: g.ActionBusy.Get, OnPress: func() { v.finish(true) }},
				}},
			}}
		}),
	}
	if s.Owned {
		if v.contribs {
			nodes = append(nodes, kit.CategorySelect(cx, locales.ChangeCategory(cx), func() string {
				if s.Category == "" {
					return "other"
				}
				return s.Category
			}, busy, func(c string) {
				g.Update(func(ctx context.Context, id string) (Skin, error) {
					var out Skin
					err := v.call(ctx, map[string]any{"operation": "keyboard_skin_set_category", "id": id, "category": c}, &out)
					return out, err
				}, locales.CategoryChanged(cx, kit.CategoryLabel(cx, c)))
			}, "own-category"))
		}
		nodes = append(nodes, kit.Unpublish(cx, locales.Unpublish(cx), locales.UnpublishMessage(cx, s.Name),
			func() bool { return g.ActionBusy.Get() || v.trial.Get() != nil }, g.ConfirmUnpublish, g.ActionBusy.Get,
			func() {
				if v.trial.GetUntracked() == nil {
					g.Unpublish(locales.Unpublished(cx))
				}
			}))
	} else {
		if v.contribs {
			nodes = append(nodes, kit.RatingButtons(cx, locales.RatingHelp(cx), g.ActionBusy.Get, g.Rate))
		}
		if g.CanReport() {
			nodes = append(nodes, kit.ReportSection(cx, g.ActionBusy.Get, g.Report))
		}
		if v.rust.Has("account") {
			nodes = append(nodes, kit.Block{Client: v.rust, Where: kit.Where{Account: v.where.Account}, Kind: kit.KindKeyboardSkins, ID: s.ID, Author: s.Author,
				Mobile: v.mobile, Busy: busy, OnBlocked: func(notice string) {
					t := v.trial.GetUntracked()
					if t == nil {
						g.Blocked(notice)
						return
					}
					id := t.ID
					g.Run(func(context.Context) error { return v.finishNow(id, false) }, func() {
						v.trial.Set(nil)
						v.st.Reload()
						g.Blocked(notice)
					}, kit.ActionOptions{})
				}})
		}
	}
	return core.View{TestID: "keyboard-detail", Style: core.Style{Gap: 12, MaxWidth: core.Pt(560)}, Children: nodes}
}

// publishDialog publishes a design saved in 我的皮肤 (CommunitySkinPublishDialog).
func (v *gallery) publishDialog(cx *core.Scope) core.Node {
	if !v.publishOpen.Get() {
		return core.View{}
	}
	saved := core.NewSignalFunc[[]keyboard.Saved](cx, nil, func(a, b []keyboard.Saved) bool { return false })
	selected := core.NewSignal(cx, "")
	loading := core.NewSignal(cx, true)
	busy := core.NewSignal(cx, false)
	failure := core.NewSignal(cx, "")
	signIn := core.NewSignal(cx, false)
	category := core.NewSignal(cx, "other")
	meta := kit.NewPublication(cx)
	root := v.stateRoot
	var items []keyboard.Saved
	rust.Do(cx, func(ctx context.Context) error {
		var err error
		items, err = keyboard.LoadLibrary(ctx, v.rust, root)
		return err
	}, func(err error) {
		loading.Set(false)
		if err != nil {
			failure.Set(kit.KeyboardPublishMessage(cx, err))
			signIn.Set(kit.NeedsSignIn(err))
			return
		}
		saved.Set(items)
		if len(items) > 0 {
			selected.Set(items[0].ID)
			meta.Name.Set(items[0].Name)
		}
	})
	choice := func() *keyboard.Saved {
		for _, s := range saved.Get() {
			if s.ID == selected.Get() {
				out := s
				return &out
			}
		}
		return nil
	}
	working := func() bool { return loading.Get() || busy.Get() }
	closeDialog := func() {
		if !busy.GetUntracked() {
			v.publishOpen.Set(false)
		}
	}
	submit := func() {
		item := core.Untracked(cx, choice)
		if core.Untracked(cx, working) || item == nil {
			return
		}
		f := kit.PublishFields(meta.Name.GetUntracked(), meta.Description.GetUntracked())
		if !f.NameValid || !f.DescriptionOK || !meta.Agreed.GetUntracked() {
			failure.Set(locales.InvalidPublication(cx))
			return
		}
		busy.Set(true)
		failure.Set("")
		signIn.Set(false)
		action := map[string]any{"operation": "keyboard_skin_publish", "id": meta.ID.GetUntracked(), "name": f.Name, "description": f.Description,
			"design": item.Design, "category": category.GetUntracked()}
		rust.Do(cx, func(ctx context.Context) error { return v.call(ctx, action, nil) }, func(err error) {
			busy.Set(false)
			if err != nil {
				failure.Set(kit.KeyboardPublishMessage(cx, err))
				signIn.Set(kit.NeedsSignIn(err))
				return
			}
			v.publishOpen.Set(false)
			v.g.Notice.Set(locales.Published(v.cx))
			v.g.Reload()
		})
	}
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		if loading.Get() {
			return ui.Text(locales.LibraryLoading(cx), 12.5, ui.Regular, colors.Muted)
		}
		items := saved.Get()
		if len(items) == 0 {
			return ui.Text(locales.NoDesigns(cx), 12.5, ui.Regular, colors.Muted)
		}
		var opts []ui.Option[string]
		for _, s := range items {
			opts = append(opts, ui.Option[string]{Value: s.ID, Label: s.Name})
		}
		return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			ui.Select[string]{Options: opts, Value: selected.Get, Label: locales.ChooseDesign(cx), TestID: "publish-design", Disabled: working,
				OnChange: func(id string) {
					selected.Set(id)
					meta.Reset()
					for _, s := range items {
						if s.ID == id {
							meta.Name.Set(s.Name)
						}
					}
				}},
			core.Dynamic(func(cx *core.Scope) core.Node {
				item := choice()
				if item == nil {
					return core.View{}
				}
				d := item.Design
				return keyboard.Preview{Design: func() keyboard.Design { return d }, Label: locales.PreviewOf(cx, item.Name), TestID: "publish-preview"}
			}),
			meta.Fields(cx, locales.Agreement(cx), working),
			kit.CategorySelect(cx, locales.PublishCategory(cx), category.Get, working, func(c string) { meta.Reset(); category.Set(c) }, "publish-category"),
			ui.Text(locales.PublicWarning(cx), 12, ui.Regular, colors.Muted),
		}}
	})
	return ui.Dialog{Open: v.publishOpen.Get, Title: locales.PublishTitle(cx), TestID: "publish-dialog",
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				closeDialog()
			}
		},
		Children: []core.Node{body, kit.Feedback(cx, failure.Get, signIn.Get, "publish-error")},
		Footer: []core.Node{
			ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "publish-cancel", Disabled: busy.Get, OnPress: closeDialog},
			ui.Button{Text: locales.PublishSubmit(cx), Variant: ui.ButtonPrimary, TestID: "publish-submit", OnPress: submit,
				Disabled: func() bool { return working() || choice() == nil }},
		}}
}
