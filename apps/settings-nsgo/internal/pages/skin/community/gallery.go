package community

import (
	"context"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/pages/skin"
	"msime/settings-nsgo/internal/pages/skin/community/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the tab's id on the 主题 page.
const ID = "community"

// Order places it last, as 社区皮肤 closes desktop-skin-tabs.ts; without a community client it is not offered and the other tabs keep their places.
const Order = 40

// localTab is 本地皮肤, where an installed skin is turned on.
const localTab = "local"

func init() { skin.RegisterTab(ID, Order, locales.Tab, New, Offered) }

// Offered reports whether the host offers the candidate skin community: the desktops, with the community operations in their core.
func Offered(cx *core.Scope) bool {
	c := caps.Use(cx)
	client := rust.Use(cx)
	return !c.Mobile && client != nil && client.Has("community")
}

// gallery is one showing of the candidate skin gallery.
type gallery struct {
	cx       *core.Scope
	rust     *rust.Client
	paths    hostenv.Paths
	mobile   bool
	contribs bool

	catalog *core.Signal[*candidatepreview.Catalog]
	// where is the client for the skin root as last scanned. The gallery's list, detail and rating run on goroutines of their own, which must not read catalog, so the graph goroutine stores it here whenever catalog changes.
	where atomic.Pointer[client]
	g     *kit.Gallery[Skin]
	cache *previews

	installed      *core.Signal[bool]
	confirmReplace *core.Signal[bool]
	syncBusy       *core.Signal[bool]
	syncReport     *core.Signal[*SyncReport]
	syncError      *core.Signal[string]
	syncSignIn     *core.Signal[bool]
	publishOpen    *core.Signal[bool]
}

func never[T any](T, T) bool { return false }

// New builds the tab.
func New(cx *core.Scope) core.Node { return Gallery(cx) }

// Gallery is the candidate skin gallery, the 主题 page's 社区皮肤 tab and the desktop 社区 page's 皮肤 tab.
func Gallery(cx *core.Scope) core.Node {
	client := rust.Use(cx)
	if client == nil {
		return core.View{}
	}
	c := caps.Use(cx)
	v := &gallery{cx: cx, rust: client, paths: hostenv.UsePaths(cx), mobile: c.Mobile, contribs: c.Bool("community_contribution", true),
		catalog: core.NewSignalFunc[*candidatepreview.Catalog](cx, nil, never), cache: &previews{},
		installed: core.NewSignal(cx, false), confirmReplace: core.NewSignal(cx, false),
		syncBusy: core.NewSignal(cx, false), syncReport: core.NewSignalFunc[*SyncReport](cx, nil, never), syncError: core.NewSignal(cx, ""),
		syncSignIn: core.NewSignal(cx, false), publishOpen: core.NewSignal(cx, false)}
	v.storeClient()
	cl := v.client
	v.g = kit.NewGallery(cx, kit.Source[Skin]{
		List: func(ctx context.Context, o int, s string, m bool, cat string) (kit.Page[Skin], error) {
			return cl().list(ctx, o, s, m, cat)
		},
		Detail:    func(ctx context.Context, id string) (Skin, error) { return cl().detail(ctx, id) },
		Rate:      func(ctx context.Context, id string, n int) error { return cl().rate(ctx, id, n) },
		Unpublish: func(ctx context.Context, id string) error { return cl().unpublish(ctx, id) },
		Report:    func(ctx context.Context, id, r, d string) error { return cl().report(ctx, id, r, d) },
		Message:   func(cx *core.Scope, err error) string { return kit.CandidateSkinMessage(cx, err, false) },
	}, false)
	v.scan()
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if sel := v.g.Selected.Get(); sel != nil {
			return v.detail(cx, *sel)
		}
		return v.list(cx)
	})
}

// client is the community client for the skin root as last scanned; any goroutine may call it.
func (v *gallery) client() client { return *v.where.Load() }

// storeClient makes client follow catalog. Call it on the graph goroutine.
func (v *gallery) storeClient() {
	w := kit.WhereOf(v.paths)
	if cat := v.catalog.GetUntracked(); cat != nil {
		w.Skins = cat.Directory
	}
	v.where.Store(&client{rust: v.rust, where: w})
}

// scan reads the skin root, whose path the install, sync and publish operations need and whose packages an install would replace.
func (v *gallery) scan() {
	dir := v.paths.PreferencesDirectory
	var cat candidatepreview.Catalog
	rust.Do(v.cx, func(ctx context.Context) error {
		var err error
		cat, err = candidatepreview.LoadCatalog(ctx, v.rust, dir)
		return err
	}, func(err error) {
		if err == nil {
			v.catalog.Set(&cat)
			v.storeClient()
		}
	})
}

func (v *gallery) list(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	g := v.g
	title := ui.Text(locales.Title(cx), 18, ui.Medium, colors.Text)
	title.Role = core.RoleHeader
	header := core.View{Style: core.Style{Gap: 10}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
			title, helpButton(cx),
		}},
		core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
			kit.SearchField(cx, locales.Search(cx), g.Search, func(q string) { g.RequestList(q, false) }, "gallery-search"),
		}},
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, AlignItems: core.AlignCenter}, Children: v.toolbar(cx)},
	}}
	syncNotice := func() string {
		r := v.syncReport.Get()
		if r == nil {
			return ""
		}
		state := locales.SyncDone(cx)
		if r.Stopped != nil {
			state = locales.SyncStopped(cx)
		}
		return locales.SyncReport(cx, state, strconv.Itoa(len(r.Downloaded)), strconv.Itoa(len(r.Uploaded)), strconv.Itoa(len(r.DeletedLocal)),
			strconv.Itoa(len(r.DeletedCloud)), strconv.Itoa(len(r.Skipped)))
	}
	empty := func() string {
		if g.ListBusy.Get() || len(g.Items.Get()) > 0 {
			return ""
		}
		if g.Mine.Get() {
			return locales.EmptyMine(cx)
		}
		return locales.Empty(cx)
	}
	return core.View{TestID: "candidate-gallery", Style: core.Style{Gap: 14}, Children: []core.Node{
		header,
		kit.Feedback(cx, v.syncError.Get, v.syncSignIn.Get, "sync-error"),
		kit.Text(cx, syncNotice, "sync-report", false),
		kit.CategoryFilter(cx, locales.CategoryFilter(cx), g.Category.Get, g.ChangeCategory, "category"),
		kit.Feedback(cx, g.Error.Get, g.SignIn.Get, "gallery-error"),
		kit.Text(cx, g.Notice.Get, "gallery-notice", false),
		kit.Text(cx, empty, "gallery-empty", false),
		core.Dynamic(v.grid),
		kit.LoadMore(cx, g.HasMore.Get, g.ListBusy.Get, locales.Loading(cx), func() { g.RequestList("", true) }, "load-more"),
		core.Dynamic(v.publishDialog),
	}}
}

// helpButton holds the gallery's explanation, which the React header shows as its help.
func helpButton(cx *core.Scope) core.Node {
	return row.Help{Title: locales.Title(cx), Paragraphs: []string{locales.Help(cx), locales.HelpMCP(cx)}, TestID: "gallery-help"}
}

func (v *gallery) toolbar(cx *core.Scope) []core.Node {
	g := v.g
	nodes := []core.Node{
		kit.Scope(cx, locales.Scope(cx), locales.ScopeAll(cx), locales.ScopeMine(cx), g.Mine.Get, g.ChangeMine, "scope"),
		core.View{Style: core.Style{FlexGrow: 1}},
		core.Dynamic(func(cx *core.Scope) core.Node {
			text, label := locales.Sync(cx), locales.SyncLabel(cx)
			if v.syncBusy.Get() {
				text, label = locales.Syncing(cx), locales.SyncingLabel(cx)
			}
			return ui.Button{Text: text, Label: label, Variant: ui.ButtonSecondary, TestID: "sync", Disabled: v.syncBusy.Get, OnPress: v.sync}
		}),
	}
	if v.contribs {
		nodes = append(nodes, ui.Button{Text: locales.Publish(cx), Label: locales.PublishLabel(cx), Variant: ui.ButtonPrimary, TestID: "publish-open",
			OnPress: func() { v.publishOpen.Set(true) }})
	}
	return nodes
}

// sync syncs the skin root with one's library, only when asked; downloads and local deletions change the root, so it is scanned again.
func (v *gallery) sync() {
	if v.syncBusy.GetUntracked() {
		return
	}
	v.syncBusy.Set(true)
	v.syncReport.Set(nil)
	v.syncError.Set("")
	v.syncSignIn.Set(false)
	var report SyncReport
	c := v.client()
	rust.Do(v.cx, func(ctx context.Context) error {
		return c.call(ctx, map[string]any{"operation": "candidate_skin_sync"}, &report)
	}, func(err error) {
		v.syncBusy.Set(false)
		if err != nil {
			v.syncError.Set(kit.CandidateSkinMessage(v.cx, err, false))
			v.syncSignIn.Set(kit.NeedsSignIn(err))
			return
		}
		v.syncReport.Set(&report)
		if len(report.Downloaded) > 0 || len(report.DeletedLocal) > 0 {
			v.scan()
		}
	})
}

func (v *gallery) grid(cx *core.Scope) core.Node {
	items := v.g.Items.Get()
	var cards []core.Node
	for _, s := range items {
		cards = append(cards, v.card(cx, s))
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 12}, Children: cards}
}

// authorLine says who made an entry, with the owner's badges (CommunityCardAuthor).
func authorLine(cx *core.Scope, s Skin) string {
	parts := []string{}
	if l := kit.CategoryLabel(cx, s.Category); l != "" {
		parts = append(parts, l)
	}
	who := s.Author
	if s.Owned {
		who = locales.Mine(cx)
	}
	line := who
	if s.Visibility == Private {
		line += locales.PrivateSuffix(cx)
	}
	if s.Owned && s.Moderation == "removed" {
		line += locales.RemovedSuffix(cx)
	}
	return strings.Join(append(parts, line), " · ")
}

func (v *gallery) card(cx *core.Scope, s Skin) core.Node {
	colors := ui.ColorsOf(cx)
	nodes := []core.Node{
		v.previewImage(cx, s, 120),
		ui.Text(s.Name, 14, ui.Medium, colors.Text),
		ui.Text(authorLine(cx, s), 12, ui.Regular, colors.Muted),
		ui.Text("↓ "+kit.Number(s.Downloads)+"  ☆ "+kit.Rating(cx, s.RatingCount, s.RatingAverage), 12, ui.Regular, colors.Muted),
	}
	if a := strings.TrimSpace(s.License.Assets); a != "" {
		nodes = append(nodes, ui.Text(locales.AssetLicense(cx, a), 11.5, ui.Regular, colors.Muted))
	}
	return core.View{Role: core.RoleButton, Accessible: true, Label: locales.OpenLabel(cx, s.Name), TestID: "skin-" + s.ID,
		OnPress:  func(core.PressEvent) { v.g.Open(s) },
		Style:    core.Style{Width: core.Pt(220), Gap: 6, Padding: core.All(12), CornerRadius: 10, BorderWidth: 1, BorderColor: colors.Border()},
		Children: nodes}
}

// previewImage is an entry's preview, read once per revision for its card and detail.
func (v *gallery) previewImage(cx *core.Scope, s Skin, height core.Points) core.Node {
	colors := ui.ColorsOf(cx)
	c := v.client()
	res := core.NewResource(cx, func() (string, bool) { return s.ID + "\x00" + s.UpdatedAt, true },
		func(ctx context.Context, _ string, _ core.ResourceInfo) ([]byte, error) {
			if data, ok := v.cache.get(s.ID, s.UpdatedAt); ok {
				return data, nil
			}
			data, err := c.preview(ctx, s.ID)
			if err == nil {
				v.cache.put(s.ID, s.UpdatedAt, data)
			}
			return data, err
		})
	return core.View{Style: core.Style{Height: core.Pt(height), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, CornerRadius: 8,
		Background: core.RGBA(0x808080, 0.08), Overflow: core.Hidden},
		Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			data, ok := res.Get()
			switch {
			case res.Err() != nil:
				return ui.Text(locales.PreviewFailed(cx), 12, ui.Regular, colors.Muted)
			case !ok:
				return ui.Text(locales.PreviewLoading(cx), 12, ui.Regular, colors.Muted)
			}
			return core.Image{Source: core.ImageSource{Data: data}, ResizeMode: core.Contain, TestID: "preview-" + s.ID,
				Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}}
		})}}
}

// install downloads the open entry into the skin root, asking first when a package of its id is there (communityInstallPreflight), so a package the user would refuse is never downloaded.
func (v *gallery) install(replace bool) {
	sel := v.g.Selected.GetUntracked()
	if sel == nil {
		return
	}
	target := *sel
	v.installed.Set(false)
	c := v.client()
	dir := v.paths.PreferencesDirectory
	conflict := false
	v.g.Run(func(ctx context.Context) error {
		if !replace {
			if cat, err := candidatepreview.LoadCatalog(ctx, v.rust, dir); err == nil && installedPackage(cat, target.PackageID) {
				conflict = true
				return nil
			}
		}
		if c.where.Skins == "" {
			cat, err := candidatepreview.LoadCatalog(ctx, v.rust, dir)
			if err != nil {
				return err
			}
			c.where.Skins = cat.Directory
		}
		return c.install(ctx, target.ID, replace)
	}, func() {
		if conflict {
			v.confirmReplace.Set(true)
			return
		}
		v.confirmReplace.Set(false)
		v.installed.Set(true)
		v.scan()
	}, kit.ActionOptions{ClearNotice: true,
		Ignore: func(err error) bool { return kit.Code(err) == "candidate_skin_exists" },
		OnError: func(err error) {
			if kit.Code(err) == "candidate_skin_exists" {
				v.confirmReplace.Set(true)
			}
		}})
}

func (v *gallery) detail(cx *core.Scope, s Skin) core.Node {
	colors := ui.ColorsOf(cx)
	g := v.g
	busy := func() bool { return g.ActionBusy.Get() || g.DetailBusy.Get() }
	version := ""
	if s.Version != "" {
		version = "v" + s.Version
	}
	var note []string
	for _, p := range []string{kit.CategoryLabel(cx, s.Category), s.Author, version} {
		if p != "" {
			note = append(note, p)
		}
	}
	owned := locales.Mine(cx)
	if s.Visibility == Private {
		owned = locales.Private(cx)
	}
	nodes := []core.Node{
		kit.Back(cx, g.ActionBusy.Get, g.CloseDetail),
		v.previewImage(cx, s, 220),
		kit.Detail{Title: s.Name, Note: strings.Join(note, " · "), Description: s.Description, Owned: s.Owned, OwnedLabel: owned, Removed: s.Moderation == "removed",
			Downloads: s.Downloads, RatingCount: s.RatingCount, RatingAverage: s.RatingAverage, MyRating: s.MyRating}.Head(cx),
	}
	if line := licenseLine(cx, s.License.Assets, s.License.Code, s.License.Source); line != "" {
		nodes = append(nodes, ui.Text(line, 12, ui.Regular, colors.Muted))
	}
	nodes = append(nodes,
		core.Show{When: g.DetailBusy.Get, Then: func(cx *core.Scope) core.Node {
			return ui.Text(locales.DetailLoading(cx), 12, ui.Regular, colors.Muted)
		}},
		kit.Text(cx, g.Notice.Get, "detail-notice", false),
		kit.Feedback(cx, g.Error.Get, g.SignIn.Get, "detail-error"),
		core.Dynamic(func(cx *core.Scope) core.Node { return v.installActions(cx, s) }),
	)
	if s.Owned {
		visibility, text := Private, locales.MakePrivate(cx)
		notice := locales.NowPrivate(cx)
		if s.Visibility == Private {
			visibility, text, notice = Public, locales.MakePublic(cx), locales.NowPublic(cx)
		}
		nodes = append(nodes,
			ui.Button{Text: text, Variant: ui.ButtonSecondary, TestID: "visibility", Disabled: busy,
				OnPress: func() { g.Update(v.client().update("candidate_skin_set_visibility", visibility), notice) }},
			kit.CategorySelect(cx, locales.ChangeCategory(cx), func() string {
				if s.Category == "" {
					return "other"
				}
				return s.Category
			}, busy, func(c string) {
				g.Update(v.client().update("candidate_skin_set_category", c), locales.CategoryChanged(cx, kit.CategoryLabel(cx, c)))
			}, "own-category"))
		if s.Visibility == Public {
			nodes = append(nodes, kit.Unpublish(cx, locales.Unpublish(cx), locales.UnpublishMessage(cx, s.Name), g.ActionBusy.Get, g.ConfirmUnpublish, g.ActionBusy.Get,
				func() { g.Unpublish(locales.Unpublished(cx)) }))
		}
	} else {
		nodes = append(nodes, kit.RatingButtons(cx, locales.RatingHelp(cx), g.ActionBusy.Get, g.Rate))
		if g.CanReport() {
			nodes = append(nodes, kit.ReportSection(cx, g.ActionBusy.Get, g.Report))
		}
		if v.rust.Has("account") {
			nodes = append(nodes, kit.Block{Client: v.rust, Where: kit.WhereOf(v.paths), Kind: kit.KindCandidateSkins, ID: s.ID, Author: s.Author,
				Mobile: v.mobile, Busy: busy, OnBlocked: g.Blocked})
		}
	}
	return core.View{TestID: "candidate-detail", Style: core.Style{Gap: 12, MaxWidth: core.Pt(560)}, Children: nodes}
}

// installActions are 下载并安装, the question before a replacement, and after an install the way to turn it on.
func (v *gallery) installActions(cx *core.Scope, s Skin) core.Node {
	g := v.g
	if v.installed.Get() {
		nodes := []core.Node{kit.Text(cx, func() string { return locales.Installed(cx) }, "installed", false)}
		if show := shell.TabSwitch(cx, localTab); show != nil {
			nodes = append(nodes, ui.Button{Text: locales.TurnOn(cx), Variant: ui.ButtonPrimary, TestID: "turn-on", OnPress: show})
		}
		return core.View{Style: core.Style{Gap: 6}, Children: nodes}
	}
	nodes := []core.Node{ui.Button{Text: locales.Install(cx), Variant: ui.ButtonPrimary, TestID: "install",
		Disabled: func() bool { return g.ActionBusy.Get() || g.DetailBusy.Get() }, OnPress: func() { v.install(false) }}}
	if v.confirmReplace.Get() {
		nodes = append(nodes, ui.AlertDialog{Open: v.confirmReplace.Get, Title: locales.ReplaceTitle(cx), Description: locales.ReplaceMessage(cx, s.PackageID), TestID: "replace-confirm",
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					v.confirmReplace.Set(false)
				}
			},
			Actions: []ui.AlertAction{
				{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "replace-cancel", OnPress: func() { v.confirmReplace.Set(false) }},
				{Text: locales.Replace(cx), Variant: ui.ButtonPrimary, TestID: "replace-ok", OnPress: func() { v.confirmReplace.Set(false); v.install(true) }},
			}})
	}
	return core.View{Style: core.Style{Gap: 6}, Children: nodes}
}

// licenseLine states a package's licences (communityLicenseLine).
func licenseLine(cx *core.Scope, assets, code, source string) string {
	var parts []string
	if a := strings.TrimSpace(assets); a != "" {
		parts = append(parts, locales.AssetLicense(cx, a))
	}
	if c := strings.TrimSpace(code); c != "" {
		parts = append(parts, locales.CodeLicense(cx, c))
	}
	if s := strings.TrimSpace(source); s != "" {
		parts = append(parts, locales.SourceLine(cx, s))
	}
	return strings.Join(parts, " / ")
}
