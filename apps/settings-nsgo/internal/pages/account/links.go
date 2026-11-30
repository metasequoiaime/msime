package account

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/account/locales"
	"msime/settings-nsgo/internal/pages/community/home"
	"msime/settings-nsgo/internal/pages/community/resources"
	"msime/settings-nsgo/internal/pages/skin/editor"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
)

// Panel surfaces the page opens on desktops.
const (
	CloudClipboardSurface  = "cloud-clipboard"
	CloudDictionarySurface = "cloud-dictionary"
)

// link is a row that leads somewhere, with its title and an optional value at the end.
func link(cx *core.Scope, title, value string, disabled func() bool, press func(), testID string) core.Node {
	colors := ui.ColorsOf(cx)
	children := []core.Node{core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1}, Children: []core.Node{ui.Text(title, 14, ui.Regular, colors.Text)}}}
	if value != "" {
		children = append(children, ui.Text(value, 13, ui.Regular, colors.Muted))
	}
	children = append(children, ui.Text("›", 16, ui.Regular, colors.Muted))
	return ui.Press{Label: title, TestID: testID, Disabled: disabled, OnPress: press,
		Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, MinHeight: core.Pt(40), Padding: core.Symmetric(6, 12)},
		Children: children}
}

// offered reports whether page id is registered and this host has it.
func (p *page) offered(id string) bool {
	_, ok := shell.Lookup(id)
	return ok && p.caps.Page(id)
}

// goTo opens page id inside the settings.
func (p *page) goTo(id string) func() { return func() { shell.Navigate(p.cx, "settings:"+id) } }

// openPanel opens a desktop panel, saying so when it cannot.
func (p *page) openPanel(surface string, failed func(*core.Scope) string) func() {
	return func() {
		p.open(func(ctx context.Context, sh platform.Shell) error { return sh.OpenPanel(ctx, surface) }, failed)
	}
}

// communityResources reports whether the 社区 page has the dictionary and reply galleries the 我的内容 rows open.
func (p *page) communityResources(cx *core.Scope) bool { return resources.DictionariesOffered(cx) }

// replies reports whether the reply template rows show: the reply templates are 高情商回复 prompts, which only a host offering AI generation has.
func (p *page) replies(cx *core.Scope) bool { return resources.RepliesOffered(cx) }

// localDesigns reports whether 我的设计 shows: the keyboard skins saved on this device, on hosts with a designer.
func (p *page) localDesigns(cx *core.Scope) bool { return editor.KeyboardOffered(cx) }

func (p *page) openLocalDesigns() {
	shell.RequestTab("skin", editor.KeyboardID)
	shell.Navigate(p.cx, "settings:skin")
}

// content is 我的内容: the designs saved here and, once signed in, one's published and saved community work.
func (p *page) content(cx *core.Scope, user *User) core.Node {
	busy := p.busy.Get
	var rows []core.Node
	if p.localDesigns(cx) {
		if p.mobile {
			rows = append(rows, link(cx, locales.LocalDesigns(cx), "", busy, p.openLocalDesigns, "local-designs"))
		} else {
			rows = append(rows, row.Row{Title: locales.LocalDesigns(cx), Help: []string{locales.LocalDesignsHelp(cx)}, TestID: "local-designs",
				Control: ui.Button{Text: locales.OpenDesigner(cx), Variant: ui.ButtonSecondary, TestID: "local-designs-open", Disabled: busy, OnPress: p.openLocalDesigns}})
		}
	}
	if user != nil {
		// Phones have the keyboard skin gallery on the 社区 page; the desktops' 社区 page has none to open on.
		if p.mobile && p.rustHas("community") {
			rows = append(rows, link(cx, locales.PublishedSkins(cx), "", busy, func() { home.Open(p.cx, home.PublishedSkins) }, "published-skins"))
		}
		if p.communityResources(cx) {
			rows = append(rows, link(cx, locales.PublishedDictionary(cx), "", busy, func() { home.Open(p.cx, home.PublishedDictionary) }, "published-dictionary"))
			if p.replies(cx) {
				rows = append(rows, link(cx, locales.PublishedReply(cx), "", busy, func() { home.Open(p.cx, home.PublishedReply) }, "published-reply"))
			}
			rows = append(rows, link(cx, locales.SavedDictionary(cx), "", busy, func() { home.Open(p.cx, home.SavedDictionary) }, "saved-dictionary"))
			if p.replies(cx) {
				rows = append(rows, link(cx, locales.SavedReply(cx), "", busy, func() { home.Open(p.cx, home.SavedReply) }, "saved-reply"))
			}
		}
	}
	if len(rows) == 0 {
		return core.View{}
	}
	return row.Group{Title: locales.ContentGroup(cx), Rows: rows, TestID: "content"}
}

func (p *page) rustHas(method string) bool { return p.api.client != nil && p.api.client.Has(method) }

// main is the page under the status lines: the profile card or the sign-in, then the groups of this host.
func (p *page) main(cx *core.Scope, user *User) []core.Node {
	nodes := []core.Node{p.statusLines(cx, p.failure.Get, p.notice.Get, "account")}
	if user != nil {
		nodes = append(nodes, p.card(cx))
	} else {
		nodes = append(nodes, p.signIn.view(cx))
	}
	if p.mobile {
		return append(nodes, p.mobileGroups(cx, user)...)
	}
	if user != nil {
		u := *user
		nodes = append(nodes, core.Show{When: p.editing.Get, Then: func(cx *core.Scope) core.Node { return p.profileDialog(cx, u) }})
		if p.syncOffered() {
			nodes = append(nodes, p.syncCard(cx, u))
		}
		nodes = append(nodes, p.qqCard(cx, u, true))
		// macOS opens the cloud clipboard only from the input method's menu, which gives it the session to paste into.
		if p.caps.Platform != hostenv.PlatformMacOS && p.caps.Can(platform.CanOpenPanel) {
			nodes = append(nodes, row.Group{Title: locales.CloudGroup(cx), TestID: "cloud", Rows: []core.Node{
				link(cx, locales.CloudClipboard(cx), "", p.busy.Get, p.openPanel(CloudClipboardSurface, locales.OpenPanelFailed), "cloud-clipboard")}})
		}
	}
	nodes = append(nodes, p.content(cx, user))
	if user != nil {
		nodes = append(nodes, p.sessionGroup(cx), p.confirmDialog(cx, false))
	}
	return nodes
}

// sessionGroup is the desktop 账号 group: sign out here, everywhere, or close the account.
func (p *page) sessionGroup(cx *core.Scope) core.Node {
	busy := p.busy.Get
	return row.Group{Title: locales.AccountGroup(cx), TestID: "session", Rows: []core.Node{
		row.Row{Title: locales.ThisDevice(cx), Help: []string{locales.ThisDeviceHelp(cx)}, TestID: "this-device",
			Control: ui.Button{Text: locales.SignOut(cx), Variant: ui.ButtonSecondary, TestID: "logout", Disabled: busy, OnPress: func() { p.signOut(false) }}},
		row.Row{Title: locales.AllDevices(cx), Help: []string{locales.AllDevicesHelp(cx)}, TestID: "all-devices",
			Control: ui.Button{Text: locales.SignOutAll(cx), Variant: ui.ButtonSecondary, TestID: "logout-all", Disabled: busy, OnPress: func() { p.confirmation.Set(confirmLogoutAll) }}},
		row.Row{Title: locales.DeleteAccount(cx), Help: []string{locales.DeleteHelp(cx)}, TestID: "delete",
			Control: ui.Button{Text: locales.DeleteAccount(cx), Variant: ui.ButtonSecondary, Color: ui.ColorsOf(cx).Danger, TestID: "delete-open", Disabled: busy,
				OnPress: func() { p.confirmation.Set(confirmDelete) }}},
	}}
}

// mobileGroups are the phone's 我的 groups (the design's meGroups): tools, sync, one's content, the general pages and support.
func (p *page) mobileGroups(cx *core.Scope, user *User) []core.Node {
	busy := p.busy.Get
	var nodes []core.Node
	var tools []core.Node
	if user != nil && p.caps.Can(platform.CanOpenPanel) {
		tools = append(tools,
			link(cx, locales.CloudClipboard(cx), "", busy, p.openPanel(CloudClipboardSurface, locales.OpenPanelFailed), "cloud-clipboard"),
			link(cx, locales.CloudDictionary(cx), "", busy, p.openPanel(CloudDictionarySurface, locales.OpenPanelFailed), "cloud-dictionary"))
	}
	switch {
	case p.offered("download"):
		tools = append(tools, link(cx, locales.OtherPlatforms(cx), "", busy, p.goTo("download"), "download"))
	case p.caps.Can(platform.CanOpenURL):
		tools = append(tools, link(cx, locales.OtherPlatforms(cx), "", busy, func() { p.openURL(DesktopDownloadURL) }, "download"))
	}
	if len(tools) > 0 {
		nodes = append(nodes, row.Group{Title: locales.ToolsGroup(cx), Rows: tools, TestID: "tools"})
	}
	if user != nil {
		nodes = append(nodes, row.Group{Title: locales.SyncGroup(cx), TestID: "sync-group", Rows: []core.Node{
			link(cx, locales.QqTitle(cx), "", busy, func() { p.sub.Set(subQQ) }, "qq-open")}})
	}
	nodes = append(nodes, p.content(cx, user))
	nodes = append(nodes, p.generalGroups(cx)...)
	return nodes
}

// generalGroups are the rows every phone 我的 ends with, with or without an account: privacy and the devices, then help and about.
func (p *page) generalGroups(cx *core.Scope) []core.Node {
	if !p.mobile {
		return nil
	}
	busy := p.busy.Get
	var nodes []core.Node
	var general []core.Node
	if p.offered("privacy") {
		general = append(general, link(cx, locales.Privacy(cx), locales.PrivacyValue(cx), busy, p.goTo("privacy"), "privacy"))
	}
	if p.offered("devices") {
		general = append(general, link(cx, locales.Devices(cx), "", busy, p.goTo("devices"), "devices"))
	}
	if len(general) > 0 {
		nodes = append(nodes, row.Group{Title: locales.GeneralGroup(cx), Rows: general, TestID: "general"})
	}
	var support []core.Node
	if p.offered("feedback") {
		support = append(support, link(cx, locales.Feedback(cx), "", busy, p.goTo("feedback"), "feedback"))
	}
	if p.offered("about") {
		support = append(support, link(cx, locales.About(cx), "", busy, p.goTo("about"), "about"))
	}
	if len(support) > 0 {
		nodes = append(nodes, row.Group{Rows: support, TestID: "support"})
	}
	return nodes
}

// withoutAccount is the page of a host without an account client: on phones only the general rows.
func (p *page) withoutAccount(cx *core.Scope) []core.Node {
	nodes := p.generalGroups(cx)
	if len(nodes) == 0 {
		nodes = append(nodes, line(cx, func() string { return locales.NoAccount(cx) }, false, "no-account"))
	}
	return nodes
}
