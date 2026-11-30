package resources

import (
	"context"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/community/home"
	"msime/settings-nsgo/internal/pages/community/resources/locales"
	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
)

// gallery is one kind's gallery with its open detail and editor.
type gallery struct {
	cx       *core.Scope
	kind     string
	api      api
	mobile   bool
	contribs bool
	g        *kit.Gallery[Resource]

	// editor is the open publication: nil while closed, a zero Resource for a new one, else the resource being updated.
	editor *core.Signal[*Resource]
}

// New builds kind's gallery, in the scope a destination from elsewhere asked for (home.Open) or else every entry.
func New(cx *core.Scope, kind string) core.Node {
	client := rust.Use(cx)
	if client == nil {
		return core.View{}
	}
	c := caps.Use(cx)
	paths := hostenv.UsePaths(cx)
	v := &gallery{cx: cx, kind: kind, mobile: c.Mobile, contribs: c.Bool("community_contribution", true),
		api:    api{client: client, where: kit.WhereOf(paths), hostOptions: hostenv.Use(cx).HostOptions, library: libraryFile(cx, c.Mobile)},
		editor: core.NewSignalFunc[*Resource](cx, nil, func(a, b *Resource) bool { return a == b })}
	src := kit.Source[Resource]{
		// The scope travels in the gallery's category, the one filter besides the search that the kit carries with every page.
		List: func(ctx context.Context, offset int, search string, _ bool, scope string) (kit.Page[Resource], error) {
			return v.api.list(ctx, kind, scope, search, offset)
		},
		Detail:    v.api.detail,
		Rate:      v.api.rate,
		Unpublish: v.api.unpublish,
		Message:   Message,
	}
	if v.contribs {
		src.Report = func(ctx context.Context, id, reason, detail string) error {
			return v.api.report(ctx, kind, id, reason, detail)
		}
	}
	v.g = kit.NewGallery(cx, src, false)
	category := home.CategoryDictionary
	if kind == KindReply {
		category = home.CategoryReply
	}
	if view, ok := home.Take(category); ok && view.Scope != home.ScopeAll {
		v.g.ChangeCategory(view.Scope)
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if sel := v.g.Selected.Get(); sel != nil {
			return v.detail(cx, *sel)
		}
		return v.list(cx)
	})
}

func (v *gallery) title(cx *core.Scope, scope string) string {
	kind := KindTitle(cx, v.kind)
	switch {
	case scope == home.ScopeMine:
		return locales.MineTitle(cx, kind)
	case scope == home.ScopeSaved:
		return locales.SavedTitle(cx, kind)
	case v.kind == KindDictionary:
		return locales.DictionaryHeadline(cx)
	}
	return locales.ReplyHeadline(cx)
}

func (v *gallery) note(cx *core.Scope) string {
	if v.kind == KindDictionary {
		return locales.DictionaryNote(cx)
	}
	return locales.ReplyNote(cx)
}

func (v *gallery) list(cx *core.Scope) core.Node {
	g := v.g
	colors := ui.ColorsOf(cx)
	kind := KindTitle(cx, v.kind)
	heading := core.Dynamic(func(cx *core.Scope) core.Node {
		title := v.title(cx, g.Category.Get())
		t := ui.Text(title, 18, ui.Medium, colors.Text)
		t.Role = core.RoleHeader
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
			t, row.Help{Title: title, Paragraphs: []string{v.note(cx)}, TestID: "gallery-help"}}}
	})
	tools := []core.Node{
		ui.Tabs[string]{Variant: ui.TabsSegmented, Label: locales.ScopeLabel(cx, kind), TestID: "scope", Value: g.Category.Get, OnChange: g.ChangeCategory,
			Options: []ui.Option[string]{
				{Value: home.ScopeAll, Label: locales.ScopeAll(cx), TestID: "scope-all"},
				{Value: home.ScopeSaved, Label: locales.ScopeSaved(cx), TestID: "scope-saved"},
				{Value: home.ScopeMine, Label: locales.ScopeMine(cx), TestID: "scope-mine"},
			}},
		core.View{Style: core.Style{FlexGrow: 1}},
	}
	if v.contribs {
		tools = append(tools, ui.Button{Text: locales.PublishOpen(cx), Variant: ui.ButtonPrimary, TestID: "publish-open",
			OnPress: func() { v.editor.Set(&Resource{}) }})
	}
	empty := func() string {
		if g.ListBusy.Get() || len(g.Items.Get()) > 0 {
			return ""
		}
		return locales.Empty(cx, kind)
	}
	return core.View{TestID: "resource-gallery-" + v.kind, Style: core.Style{Gap: 14}, Children: []core.Node{
		heading,
		kit.SearchField(cx, locales.Search(cx, kind), g.Search, func(q string) { g.RequestList(q, false) }, "gallery-search"),
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, AlignItems: core.AlignCenter}, Children: tools},
		kit.Feedback(cx, g.Error.Get, g.SignIn.Get, "gallery-error"),
		kit.Text(cx, g.Notice.Get, "gallery-notice", false),
		kit.Text(cx, empty, "gallery-empty", false),
		core.Dynamic(func(cx *core.Scope) core.Node {
			var cards []core.Node
			for _, r := range g.Items.Get() {
				cards = append(cards, v.card(cx, r))
			}
			return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 12}, Children: cards}
		}),
		kit.LoadMore(cx, g.HasMore.Get, g.ListBusy.Get, locales.Loading(cx), func() { g.RequestList("", true) }, "load-more"),
		core.Dynamic(v.editorDialog),
	}}
}

// authorLine is a card's author: 我的作品 for one's own, with 已下架 when moderators took it down.
func authorLine(cx *core.Scope, r Resource) string {
	if !r.Owned {
		return r.Author
	}
	if r.Removed() {
		return locales.Mine(cx) + locales.RemovedSuffix(cx)
	}
	return locales.Mine(cx)
}

func (v *gallery) card(cx *core.Scope, r Resource) core.Node {
	colors := ui.ColorsOf(cx)
	icon := locales.DictionaryIcon(cx)
	description := r.Description
	if v.kind == KindReply {
		icon = locales.ReplyIcon(cx)
	}
	if description == "" {
		if v.kind == KindDictionary {
			description = locales.DictionaryFallback(cx)
		} else {
			description = locales.ReplyFallback(cx)
		}
	}
	return core.View{Role: core.RoleButton, Accessible: true, Label: locales.OpenLabel(cx, KindTitle(cx, v.kind), r.Name), TestID: "resource-" + r.ID,
		OnPress: func(core.PressEvent) { v.g.Open(r) },
		Style:   core.Style{Width: core.Pt(220), Gap: 6, Padding: core.All(12), CornerRadius: 10, BorderWidth: 1, BorderColor: colors.Border()},
		Children: []core.Node{
			ui.Text(icon, 18, ui.Medium, colors.Muted),
			ui.Text(r.Name, 14, ui.Medium, colors.Text),
			ui.Text(authorLine(cx, r), 12, ui.Regular, colors.Muted),
			ui.Text(description, 12.5, ui.Regular, colors.Text),
			ui.Text(locales.CardMetrics(cx, kit.Rating(cx, r.RatingCount, r.RatingAverage), kit.Number(r.Saves)), 12, ui.Regular, colors.Muted),
		}}
}

// reread reads resource id again into into, after an action changed it.
func (v *gallery) reread(ctx context.Context, id string, into *Resource) error {
	r, err := v.api.detail(ctx, id)
	*into = r
	return err
}

func (v *gallery) toggleSave(r Resource) {
	var updated Resource
	v.g.Run(func(ctx context.Context) error {
		if err := v.api.save(ctx, r.ID, !r.Saved); err != nil {
			return err
		}
		return v.reread(ctx, r.ID, &updated)
	}, func() { v.g.ReplaceSelected(updated) }, kit.ActionOptions{ClearNotice: true})
}

func (v *gallery) applyCloud(r Resource) {
	var result Application
	v.g.Run(func(ctx context.Context) error {
		var err error
		result, err = v.api.apply(ctx, r.ID, r.Revision)
		return err
	}, func() { v.g.Notice.Set(locales.AppliedCloud(v.cx, strconv.Itoa(result.Imported))) }, kit.ActionOptions{ClearNotice: true})
}

func (v *gallery) applyLocal(r Resource) {
	var applied int64
	now := v.cx.Now()
	v.g.Run(func(ctx context.Context) error {
		var err error
		applied, err = v.api.importLocally(ctx, r.Content.Entries, now)
		return err
	}, func() { v.g.Notice.Set(locales.AppliedLocal(v.cx, strconv.FormatInt(applied, 10))) }, kit.ActionOptions{ClearNotice: true})
}

// storeReply saves the template in the community, reads its latest version and keeps that one for the keyboard (the detail's 添加到高情商回复键盘).
func (v *gallery) storeReply(r Resource) {
	var latest Resource
	v.g.Run(func(ctx context.Context) error {
		if err := v.api.save(ctx, r.ID, true); err != nil {
			return err
		}
		if err := v.reread(ctx, r.ID, &latest); err != nil {
			return err
		}
		return v.api.storeReply(ctx, latest)
	}, func() {
		v.g.ReplaceSelected(latest)
		v.g.Notice.Set(locales.ReplyStored(v.cx))
	}, kit.ActionOptions{ClearNotice: true})
}

func (v *gallery) removeReply(r Resource) {
	v.g.Run(func(ctx context.Context) error { return v.api.removeReply(ctx, r.ID) },
		func() { v.g.Notice.Set(locales.ReplyRemoved(v.cx)) }, kit.ActionOptions{ClearNotice: true})
}

func (v *gallery) detail(cx *core.Scope, r Resource) core.Node {
	g := v.g
	colors := ui.ColorsOf(cx)
	busy := func() bool { return g.ActionBusy.Get() || g.DetailBusy.Get() }
	title := ui.Text(r.Name, 18, ui.Medium, colors.Text)
	title.Role = core.RoleHeader
	title.TestID = "detail-title"
	head := []core.Node{core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, Gap: 2}, Children: []core.Node{
		title, ui.Text(locales.DetailNote(cx, r.Author, strconv.FormatUint(uint64(r.Revision), 10)), 12, ui.Regular, colors.Muted)}}}
	if r.Owned {
		head = append(head, ui.Badge{Text: locales.Mine(cx)})
	}
	if r.Removed() {
		head = append(head, ui.Badge{Text: locales.Removed(cx)})
	}
	nodes := []core.Node{
		kit.Back(cx, g.ActionBusy.Get, g.CloseDetail),
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: head},
	}
	if r.Description != "" {
		nodes = append(nodes, ui.Text(r.Description, 13, ui.Regular, colors.Text))
	}
	nodes = append(nodes,
		ui.Text(locales.DetailMetrics(cx, kit.Number(r.Saves), kit.Rating(cx, r.RatingCount, r.RatingAverage), kit.Number(r.RatingCount)), 12, ui.Regular, colors.Muted),
		core.Show{When: g.DetailBusy.Get, Then: func(cx *core.Scope) core.Node {
			return ui.Text(locales.DetailLoading(cx), 12, ui.Regular, ui.ColorsOf(cx).Muted)
		}},
	)
	if v.kind == KindDictionary {
		nodes = append(nodes, v.entries(cx, r))
		if v.api.canImportLocally() {
			nodes = append(nodes, ui.Button{Text: locales.ApplyLocal(cx), Variant: ui.ButtonPrimary, TestID: "apply-local", Disabled: busy,
				OnPress: func() { v.applyLocal(r) }})
		}
		nodes = append(nodes, ui.Button{Text: locales.ApplyCloud(cx), Variant: ui.ButtonSecondary, TestID: "apply-cloud", Disabled: busy,
			OnPress: func() { v.applyCloud(r) }})
	} else {
		nodes = append(nodes, v.prompt(cx, r))
		if v.api.library != "" {
			nodes = append(nodes,
				ui.Button{Text: locales.StoreReply(cx), Variant: ui.ButtonPrimary, TestID: "store-reply", Disabled: busy, OnPress: func() { v.storeReply(r) }},
				ui.Button{Text: locales.RemoveReply(cx), Variant: ui.ButtonSecondary, TestID: "remove-reply", Disabled: busy, OnPress: func() { v.removeReply(r) }})
		}
	}
	saveText := locales.Save(cx)
	if r.Saved {
		saveText = locales.Unsave(cx)
	}
	nodes = append(nodes,
		kit.Text(cx, g.Notice.Get, "detail-notice", false),
		kit.Feedback(cx, g.Error.Get, g.SignIn.Get, "detail-error"),
		ui.Button{Text: saveText, Variant: ui.ButtonSecondary, TestID: "save", Disabled: busy, OnPress: func() { v.toggleSave(r) }},
	)
	if r.Owned {
		if v.contribs {
			own := r
			nodes = append(nodes, ui.Button{Text: locales.EditOpen(cx), Variant: ui.ButtonSecondary, TestID: "edit-open", Disabled: busy,
				OnPress: func() { v.editor.Set(&own) }})
		}
		nodes = append(nodes, kit.Unpublish(cx, locales.Unpublish(cx), locales.UnpublishMessage(cx, r.Name), g.ActionBusy.Get, g.ConfirmUnpublish, g.ActionBusy.Get,
			func() { g.Unpublish("") }))
	} else {
		if v.contribs {
			nodes = append(nodes, kit.RatingButtons(cx, locales.RatingHelp(cx), g.ActionBusy.Get, g.Rate))
			if g.CanReport() {
				nodes = append(nodes, kit.ReportSection(cx, g.ActionBusy.Get, g.Report))
			}
		}
		if v.api.client.Has("account") {
			nodes = append(nodes, kit.Block{Client: v.api.client, Where: kit.Where{Account: v.api.where.Account}, Kind: reportKind(v.kind), ID: r.ID, Author: r.Author,
				Mobile: v.mobile, Busy: busy, OnBlocked: g.Blocked})
		}
	}
	nodes = append(nodes, core.Dynamic(v.editorDialog))
	return core.View{TestID: "resource-detail", Style: core.Style{Gap: 12, MaxWidth: core.Pt(600)}, Children: nodes}
}

// entries previews a dictionary's entries, word and code, with where its two imports go behind the heading's "?".
func (v *gallery) entries(cx *core.Scope, r Resource) core.Node {
	colors := ui.ColorsOf(cx)
	heading := locales.EntriesHeading(cx, strconv.Itoa(len(r.Content.Entries)))
	rows := make([]core.Node, 0, len(r.Content.Entries))
	for _, e := range r.Content.Entries {
		rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Gap: 12, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
			ui.Text(e.Word, 13, ui.Regular, colors.Text), ui.Text(e.Code, 12, ui.Regular, colors.Muted)}})
	}
	h := ui.Text(heading, 14, ui.Medium, colors.Text)
	h.Role = core.RoleHeader
	return core.View{TestID: "entries", Style: core.Style{Gap: 6}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}, Children: []core.Node{
			h, row.Help{Title: heading, Paragraphs: []string{locales.ImportHelp(cx)}, TestID: "entries-help"}}},
		ui.ScrollView{Style: core.Style{MaxHeight: core.Pt(220)}, ContentStyle: core.Style{Gap: 4, Padding: core.Symmetric(8, 10)}, Children: rows},
	}}
}

func (v *gallery) prompt(cx *core.Scope, r Resource) core.Node {
	colors := ui.ColorsOf(cx)
	h := ui.Text(locales.PromptHeading(cx), 14, ui.Medium, colors.Text)
	h.Role = core.RoleHeader
	body := ui.Text(r.PromptText(), 13, ui.Regular, colors.Text)
	body.TestID = "prompt"
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{h, body}}
}

// published follows a publication: a new one shows in the list read again, an update in the detail read again.
func (v *gallery) published(existing bool, id string) {
	v.editor.Set(nil)
	if !existing {
		v.g.Reload()
		return
	}
	var updated Resource
	v.g.Run(func(ctx context.Context) error { return v.reread(ctx, id, &updated) }, func() { v.g.ReplaceSelected(updated) }, kit.ActionOptions{})
}
