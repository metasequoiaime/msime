// Package plugins is the 插件 settings page (route settings:plugins), pages/plugins-page.tsx with settings/plugins-section.tsx and settings-plugin-community-section.tsx: 我的插件 lists the installed and built-in packs by kind, in an order the user drags, opens each one's detail to choose, enable or delete it, holds 声音与效果 and the @ list, makes phrase tables, command tables, symbol sets and word books in the settings editor, imports packs from a folder or a .zip, and on the desktops that run them grants script plugins their capabilities and their order; 社区插件 is the plugin community's gallery, the same as the 社区 page's 插件 tab.
//
// Every operation goes to msime_client_plugins with the directories the host resolves (pluginkit.Roots); the page names packs by kind and id, never by path, except the folder or file the user picked to import.
package plugins

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	communityplugins "msime/settings-nsgo/internal/pages/community/plugins"
	"msime/settings-nsgo/internal/pages/plugins/locales"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/shell"
)

// ID is the page's route id.
const ID = "plugins"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Puzzle, New: New})
}

// The page's two sources.
const (
	tabMine      = "mine"
	tabCommunity = "community"
)

// New builds the page.
func New(cx *core.Scope) core.Node {
	s := newSection(cx)
	if s.st == nil {
		return core.View{}
	}
	tab := core.NewSignal(cx, tabMine)
	// A pack the community just installed opens first (a script plugin, whose grant page is the next step).
	if r := pluginkit.TakeOpen(); r != nil && s.f.hasClient {
		s.open(View{Kind: viewPack, PackKind: r.Kind, ID: r.ID})
	}
	s.load()
	mine := func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
			noteFunc(cx, s.failure.Get, "plugin-error", true),
			core.Dynamic(s.content),
			s.confirmDialog(cx),
		}}
	}
	if !s.f.community {
		return core.View{TestID: "plugins", Style: core.Style{Gap: 12}, Children: []core.Node{core.Dynamic(mine)}}
	}
	gallery := func(cx *core.Scope) core.Node {
		return communityplugins.Gallery(cx, communityplugins.Options{
			Kinds: s.communityKinds(), Mobile: s.f.touch,
			// A script plugin installs disabled: take the user to its grant page.
			OnInstalled: func(p pluginkit.Package) {
				if p.Kind == pluginkit.KindScript && s.f.scripts {
					tab.Set(tabMine)
					s.load()
					s.open(View{Kind: viewPack, PackKind: p.Kind, ID: p.ID})
				}
			},
		})
	}
	tabs := ui.Tabs[string]{Variant: ui.TabsSegmented, Label: locales.SourceLabel(cx), TestID: "plugin-source", Value: tab.Get,
		OnChange: func(v string) {
			tab.Set(v)
			if v == tabMine {
				// Back from the community: read the catalog again and start at the list.
				s.backToList()
				s.load()
			}
		},
		Options: []ui.Option[string]{{Value: tabMine, Label: locales.TabMine(cx), TestID: "tab-mine"}, {Value: tabCommunity, Label: locales.TabCommunity(cx), TestID: "tab-community"}}}
	return core.View{TestID: "plugins", Style: core.Style{Gap: 16}, Children: []core.Node{
		tabs,
		core.Dynamic(func(cx *core.Scope) core.Node {
			if tab.Get() == tabCommunity {
				return gallery(cx)
			}
			return mine(cx)
		}),
	}}
}

// communityKinds are the kinds the community offers here: a touch page's own, else every shareable one (scripts where the host runs them).
func (s *section) communityKinds() []string {
	if s.f.touch {
		return s.touchKinds()
	}
	return pluginkit.CommunityKinds(s.f.scripts)
}

// content is the open view; a view whose pack left the catalog falls back to the list.
func (s *section) content(cx *core.Scope) core.Node {
	v := s.view.Get()
	switch v.Kind {
	case viewPack:
		if s.catalogState.Get() != catalogLoaded {
			return s.listView(cx)
		}
		p, ok := s.catalog.Get().Find(v.PackKind, v.ID)
		switch {
		case !ok:
		case p.Kind == pluginkit.KindScript && s.f.scripts:
			return s.scriptView(cx, p)
		case p.Kind != pluginkit.KindScript:
			return s.packView(cx, p)
		}
	case viewMissing:
		for _, m := range s.missing() {
			if m.Kind == v.PackKind && m.ID == v.ID {
				return s.missingView(cx, m)
			}
		}
	case viewSound:
		if len(s.soundEffectParts(cx)) > 0 {
			return s.soundView(cx)
		}
	case viewMentions:
		if s.f.mentions {
			return s.mentionsView(cx)
		}
	case viewCreate:
		if s.f.authoring {
			return s.editorView(cx, nil)
		}
	case viewEdit:
		if s.f.authoring {
			target := v
			return s.editorView(cx, &target)
		}
	}
	return s.listView(cx)
}
