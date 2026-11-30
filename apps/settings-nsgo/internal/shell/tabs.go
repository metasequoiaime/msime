package shell

import (
	"fmt"
	"sort"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/legacy"
)

// Tab is one tab of a frame page (input, skin, community), registered by the package that implements it.
type Tab struct {
	ID    string
	Order int
	Title func(cx *core.Scope) string
	New   func(cx *core.Scope) core.Node
	// Visible reports whether this host offers the tab; nil always does.
	Visible func(cx *core.Scope) bool
}

// TabSet is a frame page's registry of tabs, filled by its tab packages' init functions. A frame with no tab yet shows the legacy fallback, so a frame and its tabs can migrate one at a time.
type TabSet struct {
	mu   sync.Mutex
	tabs []Tab
}

// Register adds t, keeping the tabs by Order then ID. It panics on an incomplete tab or a duplicate ID.
func (s *TabSet) Register(t Tab) {
	if t.ID == "" || t.Title == nil || t.New == nil {
		panic(fmt.Sprintf("shell: incomplete tab registration %q", t.ID))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.tabs {
		if x.ID == t.ID {
			panic(fmt.Sprintf("shell: tab %q registered twice", t.ID))
		}
	}
	s.tabs = append(s.tabs, t)
	sort.SliceStable(s.tabs, func(i, j int) bool {
		if s.tabs[i].Order != s.tabs[j].Order {
			return s.tabs[i].Order < s.tabs[j].Order
		}
		return s.tabs[i].ID < s.tabs[j].ID
	})
}

// Empty reports whether no tab has registered: the frame still lives in the legacy settings.
func (s *TabSet) Empty() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.tabs) == 0
}

// Tabs returns the registered tabs in order.
func (s *TabSet) Tabs() []Tab {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Tab(nil), s.tabs...)
}

// Render shows the frame page id: the tabs this host offers over the selected tab's content, the only tab's content alone, or the legacy fallback while none is offered.
func (s *TabSet) Render(cx *core.Scope, id string) core.Node {
	var tabs []Tab
	for _, t := range s.Tabs() {
		if t.Visible == nil || t.Visible(cx) {
			tabs = append(tabs, t)
		}
	}
	switch len(tabs) {
	case 0:
		return legacy.Fallback(cx, id)
	case 1:
		return tabs[0].New(cx)
	}
	options := make([]ui.Option[string], len(tabs))
	for i, t := range tabs {
		options[i] = ui.Option[string]{Value: t.ID, Label: t.Title(cx), TestID: "tab-" + t.ID}
	}
	byID := map[string]Tab{}
	for _, t := range tabs {
		byID[t.ID] = t
	}
	initial := tabs[0].ID
	if want := takeTabRequest(id); want != "" {
		if _, ok := byID[want]; ok {
			initial = want
		}
	}
	selected := core.NewSignal(cx, initial)
	showLiveTab(cx, id, func(tab string) bool {
		if _, ok := byID[tab]; !ok {
			return false
		}
		selected.Set(tab)
		return true
	})
	tabSwitchKey.Provide(cx, func(id string) func() {
		if _, ok := byID[id]; !ok {
			return nil
		}
		return func() { selected.Set(id) }
	})
	return core.View{TestID: "frame-" + id, Style: core.Style{Gap: 16}, Children: []core.Node{
		ui.Tabs[string]{Options: options, Value: selected.Get, OnChange: selected.Set, Label: pageTitle(cx, id)},
		core.Dynamic(func(cx *core.Scope) core.Node { return byID[selected.Get()].New(cx) }),
	}}
}

// tabRequests are the tabs pages outside a frame asked it to show, as the account page's 我发布的词库 asks the 社区 page for its 词库 tab: pending until the frame next renders, or shown at once by the frame on screen.
var tabRequests struct {
	sync.Mutex
	pending map[string]string
	live    map[string]*liveTab
}

// liveTab is a rendered frame's way to show one of its tabs.
type liveTab struct{ show func(tab string) bool }

// RequestTab shows tab of frame page frame: at once when the frame is on screen and offers it, else when the frame next renders, which then opens on that tab instead of its first. A frame that does not offer the tab opens on its first. Call it on the graph goroutine, before navigating to the frame.
func RequestTab(frame, tab string) {
	tabRequests.Lock()
	live := tabRequests.live[frame]
	if live == nil {
		if tabRequests.pending == nil {
			tabRequests.pending = map[string]string{}
		}
		tabRequests.pending[frame] = tab
	}
	tabRequests.Unlock()
	if live != nil {
		live.show(tab)
	}
}

// takeTabRequest returns and forgets the tab asked of frame before it rendered, "" without one.
func takeTabRequest(frame string) string {
	tabRequests.Lock()
	defer tabRequests.Unlock()
	tab := tabRequests.pending[frame]
	delete(tabRequests.pending, frame)
	return tab
}

// showLiveTab records how frame, rendered under cx, shows a tab, until cx is disposed.
func showLiveTab(cx *core.Scope, frame string, show func(tab string) bool) {
	live := &liveTab{show: show}
	tabRequests.Lock()
	if tabRequests.live == nil {
		tabRequests.live = map[string]*liveTab{}
	}
	tabRequests.live[frame] = live
	tabRequests.Unlock()
	cx.Run(func() {
		cx.Cleanup(func() {
			tabRequests.Lock()
			defer tabRequests.Unlock()
			// A newer render of the same frame may have replaced it already.
			if tabRequests.live[frame] == live {
				delete(tabRequests.live, frame)
			}
		})
	})
}

var tabSwitchKey = core.NewKey[func(id string) func()]("msime.shell.tabs", nil)

// TabSwitch returns what shows tab id of the frame page cx sits in, as the skin editor's 在本地皮肤中查看 does; nil when cx is not in a frame offering that tab.
func TabSwitch(cx *core.Scope, id string) func() {
	if sel := tabSwitchKey.Use(cx); sel != nil {
		return sel(id)
	}
	return nil
}

// pageTitle is page id's title, "" when it is not registered.
func pageTitle(cx *core.Scope, id string) string {
	if p, ok := Lookup(id); ok {
		return p.Title(cx)
	}
	return ""
}
