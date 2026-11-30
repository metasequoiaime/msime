// Package home is how the 社区 page opens from elsewhere (community-destination.ts and the destination state of community-home-page.tsx): the account page's 我发布的皮肤, 我发布的词库, 收藏的词库 and the two reply template rows each name a destination, Open shows the 社区 page on the tab of the destination's category, and that tab takes the destination's scope when it builds its gallery.
package home

import (
	"sync"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/community"
	"msime/settings-nsgo/internal/shell"
)

// Destination is where an entry from outside the 社区 page leads (AccountCommunityDestination, or All for the page as it opens).
type Destination string

// The destinations.
const (
	All                 Destination = "all"
	PublishedSkins      Destination = "published-skins"
	PublishedDictionary Destination = "published-dictionary"
	SavedDictionary     Destination = "saved-dictionary"
	PublishedReply      Destination = "published-reply"
	SavedReply          Destination = "saved-reply"
)

// Categories of the 社区 page, each one tab.
const (
	CategorySkin       = "skin"
	CategoryDictionary = "dictionary"
	CategoryReply      = "reply"
)

// Tab ids of the categories on the 社区 page: the 皮肤 tab of community/skins and the 词库 and 回复模板 tabs of community/resources.
const (
	TabSkins        = "skins"
	TabDictionaries = "dictionaries"
	TabReplies      = "replies"
)

// Scopes of a resource gallery: every entry, one's own, one's saved (CommunityResourceScope).
const (
	ScopeAll   = ""
	ScopeMine  = "mine"
	ScopeSaved = "saved"
)

// View is the gallery a destination opens (CommunityDestinationView): its category, the resource scope and, for skins, whether only one's own show.
type View struct {
	Category string
	Scope    string
	Mine     bool
}

// ViewOf maps d to the gallery it opens (communityDestinationView); an unknown destination opens the skins, as all does.
func ViewOf(d Destination) View {
	v := View{Category: CategorySkin}
	switch d {
	case PublishedReply, SavedReply:
		v.Category = CategoryReply
	case PublishedDictionary, SavedDictionary:
		v.Category = CategoryDictionary
	}
	switch d {
	case PublishedDictionary, PublishedReply:
		v.Scope = ScopeMine
	case SavedDictionary, SavedReply:
		v.Scope = ScopeSaved
	}
	v.Mine = d == PublishedSkins
	return v
}

// TabOf is the 社区 page's tab of category.
func TabOf(category string) string {
	switch category {
	case CategoryDictionary:
		return TabDictionaries
	case CategoryReply:
		return TabReplies
	}
	return TabSkins
}

// pending is the view of the last destination opened, until its category's gallery takes it.
var pending struct {
	sync.Mutex
	view *View
}

// Open shows the 社区 page at d: on the tab of d's category when the page offers it (else on its first, as CommunityHomePage falls back to 词库), whose gallery then opens in d's scope. Call it on the graph goroutine.
func Open(cx *core.Scope, d Destination) {
	v := ViewOf(d)
	pending.Lock()
	pending.view = &v
	pending.Unlock()
	shell.RequestTab(community.ID, TabOf(v.Category))
	shell.Navigate(cx, "settings:"+community.ID)
}

// Take returns, once, the view a destination asked of category's gallery; false when the last destination opened was for another category or there was none. A gallery calls it as it builds, so a later visit to the tab opens it as it normally opens.
func Take(category string) (View, bool) {
	pending.Lock()
	defer pending.Unlock()
	if pending.view == nil || pending.view.Category != category {
		return View{}, false
	}
	v := *pending.view
	pending.view = nil
	return v, true
}
