// Package plugins is the 插件 tab of the 社区 page and the 社区插件 source of the 插件 page (community/community-plugins.tsx with its detail, card and publish dialog): browse the community's plugin packs by kind and search, install one into the plugins directory (asking first when it would replace an installed pack of that kind and id), rate, report or block, take one's own down, and publish a pack installed on this machine. A script plugin is reviewed before it is listed and installs disabled; installing one takes the user to its grant page.
package plugins

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/community"
	"msime/settings-nsgo/internal/pages/community/plugins/locales"
	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the tab's id on the 社区 page.
const ID = "plugins"

// Order places it after the skins.
const Order = 30

// pluginsRoute is the 插件 page, where an installed script plugin is granted.
const pluginsRoute = "settings:plugins"

// KindBlock is the kind of the block and report operations for plugin packs.
const KindBlock = "plugins"

func init() { community.RegisterTab(ID, Order, locales.Tab, New, Offered) }

// Offered reports whether this host has the plugin community: the community and plugins methods and a preferences directory, under which packs install.
func Offered(cx *core.Scope) bool {
	client := rust.Use(cx)
	return client != nil && client.Has("community") && client.Has(pluginkit.Method) && hostenv.UsePaths(cx).PreferencesDirectory != ""
}

// New builds the tab for the 社区 page: a script plugin it installs is opened on the 插件 page.
func New(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	touch := c.Bool("touch_plugin_packs", false)
	scripts := !c.Mobile && c.Bool("script_plugins", false)
	kinds := pluginkit.CommunityKinds(scripts)
	if touch {
		kinds = pluginkit.TouchKinds(pluginkit.TouchFlagsOf(c))
	}
	return Gallery(cx, Options{Kinds: kinds, Mobile: touch, OnInstalled: func(p pluginkit.Package) {
		if p.Kind == pluginkit.KindScript && scripts {
			pluginkit.RequestOpen(pluginkit.OpenRequest{Kind: p.Kind, ID: p.ID})
			shell.Navigate(cx, pluginsRoute)
		}
	}})
}

// Plugin is one community publication (client-services' community CommunityPlugin).
type Plugin struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	PluginID      string   `json:"plugin_id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Author        string   `json:"author"`
	Version       string   `json:"version"`
	License       string   `json:"license"`
	Size          int64    `json:"size"`
	SHA256        string   `json:"sha256"`
	Downloads     int      `json:"downloads"`
	RatingCount   int      `json:"rating_count"`
	RatingAverage float64  `json:"rating_average"`
	Owned         bool     `json:"owned"`
	MyRating      int      `json:"my_rating"`
	CreatedAt     string   `json:"created_at"`
	Moderation    string   `json:"moderation"`
	Permissions   []string `json:"permissions"`
}

// ItemID implements kit.Item.
func (p Plugin) ItemID() string { return p.ID }

// UnderReview reports whether one's own script plugin waits for the moderators; a data pack's pending counts as passed.
func (p Plugin) UnderReview() bool {
	return p.Kind == pluginkit.KindScript && p.Owned && p.Moderation == "pending"
}

// Options shape a gallery: the kinds it lists and filters by (a touch page's, or every shareable kind), whether it runs on a touch keyboard's host, and what follows an install.
type Options struct {
	Kinds       []string
	Mobile      bool
	OnInstalled func(pluginkit.Package)
}

// listing keeps the offset the server counts in: the host leaves out kinds this client cannot install and the gallery leaves out kinds this page does not list, both still counted by the next page's offset, which kit.Gallery counts in the items it shows.
type listing struct {
	mu      sync.Mutex
	token   int
	skipped int
}

// begin starts a listing at offset (0 starts over) and returns the server's offset and the listing's token.
func (l *listing) begin(offset int) (int, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if offset == 0 {
		l.token++
		l.skipped = 0
	}
	return offset + l.skipped, l.token
}

// skip counts n left out by the page of token; an older listing's page counts nothing.
func (l *listing) skip(token, n int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if token == l.token {
		l.skipped += n
	}
}

type gallery struct {
	cx      *core.Scope
	rust    *rust.Client
	where   kit.Where
	roots   pluginkit.Roots
	once    sync.Once
	env     hostenv.Env
	paths   hostenv.Paths
	scripts bool
	opts    Options
	contrib bool
	mobile  bool

	g           *kit.Gallery[Plugin]
	installed   *core.Signal[bool]
	confirmRepl *core.Signal[bool]
	publishOpen *core.Signal[bool]
}

func (v *gallery) rootsNow() pluginkit.Roots {
	v.once.Do(func() { v.roots = pluginkit.ResolveRoots(v.env, v.paths, v.scripts) })
	return v.roots
}

func (v *gallery) call(ctx context.Context, action map[string]any, out any) error {
	return kit.Call(ctx, v.rust, v.where, action, out)
}

// catalog reads this machine's packs, for publishing and for asking before an install replaces one.
func (v *gallery) catalog(ctx context.Context) (pluginkit.Catalog, error) {
	var c pluginkit.Catalog
	err := pluginkit.Call(ctx, v.rust, v.rootsNow(), map[string]any{"operation": "catalog"}, &c)
	return c, err
}

// Gallery is the plugin community gallery.
func Gallery(cx *core.Scope, opts Options) core.Node {
	client := rust.Use(cx)
	if client == nil || !client.Has("community") {
		return core.View{}
	}
	c := caps.Use(cx)
	paths := hostenv.UsePaths(cx)
	v := &gallery{cx: cx, rust: client, env: hostenv.Use(cx), paths: paths, scripts: !c.Mobile && c.Bool("script_plugins", false), opts: opts,
		contrib: c.Bool("community_contribution", true), mobile: c.Mobile,
		installed: core.NewSignal(cx, false), confirmRepl: core.NewSignal(cx, false), publishOpen: core.NewSignal(cx, false)}
	v.where = kit.WhereOf(paths)
	v.where.StateRoot = paths.PreferencesDirectory
	l := &listing{}
	allowed := map[string]bool{}
	for _, k := range opts.Kinds {
		allowed[k] = true
	}
	src := kit.Source[Plugin]{
		List: func(ctx context.Context, offset int, search string, mine bool, kind string) (kit.Page[Plugin], error) {
			server, token := l.begin(offset)
			action := map[string]any{"operation": "plugin_list", "offset": server, "search": search, "mine": mine}
			if kind != "" {
				action["kind"] = kind
			}
			var page struct {
				Plugins []Plugin `json:"plugins"`
				HasMore bool     `json:"has_more"`
				Skipped int      `json:"skipped"`
			}
			if err := v.call(ctx, action, &page); err != nil {
				return kit.Page[Plugin]{}, err
			}
			var items []Plugin
			for _, p := range page.Plugins {
				if len(allowed) == 0 || allowed[p.Kind] {
					items = append(items, p)
				}
			}
			l.skip(token, page.Skipped+len(page.Plugins)-len(items))
			return kit.Page[Plugin]{Items: items, HasMore: page.HasMore}, nil
		},
		Detail: func(ctx context.Context, id string) (Plugin, error) {
			var p Plugin
			err := v.call(ctx, map[string]any{"operation": "plugin_detail", "id": id}, &p)
			return p, err
		},
		Rate: func(ctx context.Context, id string, stars int) error {
			return v.call(ctx, map[string]any{"operation": "plugin_rate", "id": id, "stars": stars}, nil)
		},
		Unpublish: func(ctx context.Context, id string) error {
			return v.call(ctx, map[string]any{"operation": "plugin_delete", "id": id}, nil)
		},
		Message: func(cx *core.Scope, err error) string { return Message(cx, err, false) },
	}
	if v.contrib {
		src.Report = func(ctx context.Context, id, reason, detail string) error {
			action := map[string]any{"operation": "report", "kind": KindBlock, "id": id, "reason": reason}
			if detail != "" {
				action["detail"] = detail
			}
			return v.call(ctx, action, nil)
		}
	}
	v.g = kit.NewGallery(cx, src, false)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if sel := v.g.Selected.Get(); sel != nil {
			return v.detail(cx, *sel)
		}
		return v.list(cx)
	})
}

// publishable reports whether this host publishes: it offers contributions, and it reads its own packs.
func (v *gallery) publishable() bool {
	return v.contrib && v.rust.Has(pluginkit.Method) && v.paths.PreferencesDirectory != ""
}

func (v *gallery) helpText(cx *core.Scope) string {
	switch {
	case v.opts.Mobile:
		var labels []string
		for _, k := range v.opts.Kinds {
			labels = append(labels, pluginkit.KindLabel(cx, k))
		}
		return locales.HelpTouch(cx, strings.Join(labels, "、"))
	case v.scripts:
		return locales.HelpScripts(cx)
	}
	return locales.Help(cx)
}

func (v *gallery) list(cx *core.Scope) core.Node {
	g := v.g
	colors := ui.ColorsOf(cx)
	title := ui.Text(locales.Title(cx), 18, ui.Medium, colors.Text)
	title.Role = core.RoleHeader
	heading := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
		title, row.Help{Title: locales.Title(cx), Paragraphs: []string{v.helpText(cx)}, TestID: "gallery-help"}}}
	tools := []core.Node{kit.Scope(cx, locales.Scope(cx), locales.ScopeAll(cx), locales.ScopeMine(cx), g.Mine.Get, g.ChangeMine, "scope"),
		core.View{Style: core.Style{FlexGrow: 1}}}
	if v.publishable() {
		tools = append(tools, ui.Button{Text: locales.PublishOpen(cx), Variant: ui.ButtonPrimary, TestID: "publish-open", OnPress: func() { v.publishOpen.Set(true) }})
	}
	kindButton := func(kind, label string) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			variant := ui.ButtonSecondary
			if g.Category.Get() == kind {
				variant = ui.ButtonPrimary
			}
			id := "kind-all"
			if kind != "" {
				id = "kind-" + kind
			}
			return ui.Button{Text: label, Variant: variant, Size: ui.SizeSmall, TestID: id, OnPress: func() {
				if g.Category.GetUntracked() != kind {
					g.ChangeCategory(kind)
				}
			}}
		})
	}
	kinds := []core.Node{kindButton("", locales.KindAll(cx))}
	for _, k := range v.opts.Kinds {
		kinds = append(kinds, kindButton(k, pluginkit.KindLabel(cx, k)))
	}
	empty := func() string {
		if g.ListBusy.Get() || g.Error.Get() != "" || len(g.Items.Get()) > 0 {
			return ""
		}
		filtered := g.Search.Get() != "" || g.Category.Get() != ""
		switch {
		case g.HasMore.Get() && filtered:
			return locales.EmptyPageFiltered(cx)
		case g.HasMore.Get():
			return locales.EmptyPage(cx)
		case g.Mine.Get():
			return locales.EmptyMine(cx)
		case filtered:
			return locales.EmptyFiltered(cx)
		case v.publishable():
			return locales.EmptyPublish(cx)
		}
		return locales.Empty(cx)
	}
	return core.View{TestID: "plugin-gallery", Style: core.Style{Gap: 14}, Children: []core.Node{
		heading,
		kit.SearchField(cx, locales.Search(cx), g.Search, func(q string) { g.RequestList(q, false) }, "gallery-search"),
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, AlignItems: core.AlignCenter}, Children: tools},
		core.View{Role: core.RoleGroup, Label: locales.KindFilter(cx), TestID: "kind-filter", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6}, Children: kinds},
		kit.Feedback(cx, g.Error.Get, g.SignIn.Get, "gallery-error"),
		kit.Text(cx, g.Notice.Get, "gallery-notice", false),
		kit.Text(cx, empty, "gallery-empty", false),
		core.Dynamic(func(cx *core.Scope) core.Node {
			var cards []core.Node
			for _, p := range g.Items.Get() {
				cards = append(cards, v.card(cx, p))
			}
			return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 12}, Children: cards}
		}),
		kit.LoadMore(cx, g.HasMore.Get, g.ListBusy.Get, locales.Loading(cx), func() { g.RequestList("", true) }, "load-more"),
		core.Dynamic(v.publishDialog),
	}}
}

// authorLine is a card's kind and author: 我的作品 for one's own, marked when taken down or under review.
func authorLine(cx *core.Scope, p Plugin) string {
	who := p.Author
	if p.Owned {
		who = locales.Mine(cx)
		switch {
		case p.Moderation == "removed":
			who += locales.RemovedSuffix(cx)
		case p.UnderReview():
			who += locales.ReviewSuffix(cx)
		}
	}
	return pluginkit.KindLabel(cx, p.Kind) + " · " + who
}

func (v *gallery) card(cx *core.Scope, p Plugin) core.Node {
	colors := ui.ColorsOf(cx)
	children := []core.Node{
		ui.Text(p.Name, 14, ui.Medium, colors.Text),
		ui.Text(authorLine(cx, p), 12, ui.Regular, colors.Muted),
	}
	if p.Description != "" {
		d := ui.Text(p.Description, 12, ui.Regular, colors.Muted)
		d.MaxLines = 3
		children = append(children, d)
	}
	if p.Kind == pluginkit.KindScript {
		children = append(children, ui.Text(locales.Requests(cx, pluginkit.CapabilitySummary(cx, p.Permissions)), 12, ui.Regular, colors.Muted))
	}
	children = append(children, ui.Text("↓ "+kit.Number(p.Downloads)+"  ☆ "+kit.Rating(cx, p.RatingCount, p.RatingAverage), 12, ui.Regular, colors.Muted))
	return core.View{Role: core.RoleButton, Accessible: true, Label: locales.OpenLabel(cx, p.Name), TestID: "plugin-" + p.ID,
		OnPress:  func(core.PressEvent) { v.open(p) },
		Style:    core.Style{Width: core.Pt(220), Gap: 6, Padding: core.All(12), CornerRadius: 10, BorderWidth: 1, BorderColor: colors.Border()},
		Children: children}
}

func (v *gallery) open(p Plugin) {
	v.installed.Set(false)
	v.confirmRepl.Set(false)
	v.g.Open(p)
}

func (v *gallery) closeDetail() {
	if v.g.ActionBusy.GetUntracked() {
		return
	}
	v.installed.Set(false)
	v.confirmRepl.Set(false)
	v.g.CloseDetail()
}

// install downloads, checks and installs the open plugin. Installing replaces the installed pack of that kind and id whole, so it asks first; a catalog that cannot be read does not stop it, as a .zip import would not.
func (v *gallery) install(replace bool) {
	sel := v.g.Selected.GetUntracked()
	if sel == nil {
		return
	}
	target := *sel
	v.installed.Set(false)
	var pack pluginkit.Package
	conflict := false
	v.g.Run(func(ctx context.Context) error {
		if !replace {
			if c, err := v.catalog(ctx); err == nil && c.Has(target.Kind, target.PluginID) {
				conflict = true
				return nil
			}
		}
		return v.call(ctx, map[string]any{"operation": "plugin_install", "id": target.ID, "kind": target.Kind, "plugin_id": target.PluginID}, &pack)
	}, func() {
		if conflict {
			v.confirmRepl.Set(true)
			return
		}
		v.confirmRepl.Set(false)
		v.installed.Set(true)
		if v.opts.OnInstalled != nil {
			v.opts.OnInstalled(pack)
		}
	}, kit.ActionOptions{ClearNotice: true})
}

func size(bytes int64) string {
	return strconv.FormatFloat(float64(bytes)/(1024*1024), 'f', 1, 64) + " MB"
}

func (v *gallery) detail(cx *core.Scope, p Plugin) core.Node {
	g := v.g
	colors := ui.ColorsOf(cx)
	busy := func() bool { return g.ActionBusy.Get() || g.DetailBusy.Get() }
	var note []string
	for _, part := range []string{pluginkit.KindLabel(cx, p.Kind), p.Author} {
		if part != "" {
			note = append(note, part)
		}
	}
	if p.Version != "" {
		note = append(note, "v"+p.Version)
	}
	ownedLabel := ""
	if p.UnderReview() {
		ownedLabel = locales.MineReviewing(cx)
	}
	var metrics []string
	for _, m := range []string{p.PluginID, licenseOf(cx, p.License), size(p.Size)} {
		if m != "" {
			metrics = append(metrics, m)
		}
	}
	nodes := []core.Node{
		kit.Back(cx, g.ActionBusy.Get, v.closeDetail),
		kit.Detail{Title: p.Name, Note: strings.Join(note, " · "), Description: p.Description, Owned: p.Owned, OwnedLabel: ownedLabel, Removed: p.Moderation == "removed",
			Downloads: p.Downloads, RatingCount: p.RatingCount, RatingAverage: p.RatingAverage, MyRating: p.MyRating}.Head(cx),
		ui.Text(strings.Join(metrics, " · "), 12, ui.Regular, colors.Muted),
		core.Show{When: g.DetailBusy.Get, Then: func(cx *core.Scope) core.Node {
			return ui.Text(locales.DetailLoading(cx), 12, ui.Regular, ui.ColorsOf(cx).Muted)
		}},
		kit.Text(cx, g.Notice.Get, "detail-notice", false),
	}
	if p.UnderReview() {
		nodes = append(nodes, kit.Text(cx, func() string { return locales.ReviewNote(cx) }, "review-note", false))
	}
	if p.Kind == pluginkit.KindScript {
		nodes = append(nodes, capabilities(cx, p.Permissions))
	}
	nodes = append(nodes,
		kit.Feedback(cx, g.Error.Get, g.SignIn.Get, "detail-error"),
		core.Dynamic(func(cx *core.Scope) core.Node {
			if v.installed.Get() {
				text := locales.Installed(cx)
				if p.Kind == pluginkit.KindScript {
					text = locales.InstalledScript(cx)
				}
				return kit.Text(cx, func() string { return text }, "installed", false)
			}
			if v.confirmRepl.Get() {
				return core.View{Role: core.RoleAlertDialog, Label: locales.ReplaceLabel(cx), TestID: "replace-confirm", Style: core.Style{Gap: 8, Padding: core.All(12), CornerRadius: 8, BorderWidth: 1, BorderColor: colors.Border()},
					Children: []core.Node{
						ui.Text(locales.ReplaceMessage(cx, pluginkit.KindLabel(cx, p.Kind), p.PluginID), 12.5, ui.Regular, colors.Text),
						core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
							ui.Button{Text: locales.Replace(cx), Variant: ui.ButtonPrimary, TestID: "replace-ok", Disabled: g.ActionBusy.Get, OnPress: func() { v.install(true) }},
							ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "replace-cancel", Disabled: g.ActionBusy.Get, OnPress: func() { v.confirmRepl.Set(false) }},
						}},
					}}
			}
			label := locales.Install(cx)
			if g.ActionBusy.Get() {
				label = locales.Installing(cx)
			}
			return ui.Button{Text: label, Variant: ui.ButtonPrimary, TestID: "install", Disabled: busy, OnPress: func() { v.install(false) }}
		}),
	)
	if p.Owned {
		nodes = append(nodes, kit.Unpublish(cx, locales.Unpublish(cx), locales.UnpublishMessage(cx, p.Name), g.ActionBusy.Get, g.ConfirmUnpublish, g.ActionBusy.Get,
			func() { g.Unpublish(locales.Unpublished(cx)) }))
	} else {
		if v.contrib {
			nodes = append(nodes, kit.RatingButtons(cx, locales.RatingHelp(cx), g.ActionBusy.Get, g.Rate))
		}
		if g.CanReport() {
			nodes = append(nodes, kit.ReportSection(cx, g.ActionBusy.Get, g.Report))
		}
		if v.rust.Has("account") {
			nodes = append(nodes, kit.Block{Client: v.rust, Where: kit.Where{Account: v.where.Account}, Kind: KindBlock, ID: p.ID, Author: p.Author,
				Mobile: v.mobile, Busy: busy, OnBlocked: g.Blocked})
		}
	}
	return core.View{TestID: "plugin-detail", Style: core.Style{Gap: 12, MaxWidth: core.Pt(600)}, Children: nodes}
}

func licenseOf(cx *core.Scope, license string) string {
	if license == "" {
		return ""
	}
	return locales.License(cx, license)
}

// capabilities lists what a community script plugin requests, in the grant page's plain words, calling out the two that need care, and says it installs disabled.
func capabilities(cx *core.Scope, permissions []string) core.Node {
	colors := ui.ColorsOf(cx)
	children := []core.Node{ui.Text(locales.CapabilitiesIntro(cx), 12.5, ui.Regular, colors.Muted)}
	if len(permissions) == 0 {
		children = append(children, ui.Text(locales.CapabilitiesNone(cx), 12.5, ui.Regular, colors.Muted))
	}
	unknown := false
	for _, name := range permissions {
		title := pluginkit.CapabilityTitle(cx, name)
		flagged := false
		for _, f := range pluginkit.Flagged {
			flagged = flagged || f == name
		}
		var line string
		switch {
		case title == "":
			unknown = true
			line = locales.UnknownCapability(cx, name)
		case flagged:
			line = locales.FlaggedCapability(cx, title, pluginkit.CapabilityText(cx, name))
		default:
			line = locales.Capability(cx, title, pluginkit.CapabilityText(cx, name))
		}
		c := colors.Muted
		if flagged {
			c = colors.Danger
		}
		t := ui.Text(line, 12.5, ui.Regular, c)
		t.TestID = "capability-" + name
		children = append(children, t)
	}
	if unknown {
		children = append(children, ui.Text(locales.CapabilitiesUnknown(cx), 12.5, ui.Regular, colors.Danger))
	}
	return core.View{Role: core.RoleGroup, Label: locales.CapabilitiesLabel(cx), TestID: "capabilities", Style: core.Style{Gap: 6, Padding: core.All(12), CornerRadius: 8,
		BorderWidth: 1, BorderColor: colors.Border()}, Children: children}
}
