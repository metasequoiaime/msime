package home_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/community"
	"msime/settings-nsgo/internal/pages/community/home"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestDestinationsOpenTheirCategoryAndScope(t *testing.T) {
	cases := map[home.Destination]home.View{
		home.All:                 {Category: home.CategorySkin},
		home.PublishedSkins:      {Category: home.CategorySkin, Mine: true},
		home.PublishedDictionary: {Category: home.CategoryDictionary, Scope: home.ScopeMine},
		home.SavedDictionary:     {Category: home.CategoryDictionary, Scope: home.ScopeSaved},
		home.PublishedReply:      {Category: home.CategoryReply, Scope: home.ScopeMine},
		home.SavedReply:          {Category: home.CategoryReply, Scope: home.ScopeSaved},
	}
	for d, want := range cases {
		if got := home.ViewOf(d); got != want {
			t.Errorf("%s opens %+v, want %+v", d, got, want)
		}
	}
	if home.TabOf(home.CategoryReply) != home.TabReplies || home.TabOf(home.CategoryDictionary) != home.TabDictionaries || home.TabOf(home.CategorySkin) != home.TabSkins {
		t.Error("a category's tab is wrong")
	}
}

// The test's 社区 page has three tabs that show which one opened.
func init() {
	for i, tab := range []string{home.TabSkins, home.TabDictionaries, home.TabReplies} {
		id := tab
		community.RegisterTab(id, (i+1)*10, func(*core.Scope) string { return id }, func(cx *core.Scope) core.Node {
			text := ui.Text("tab "+id, 13, ui.Regular, ui.ColorsOf(cx).Text)
			text.TestID = "shown-" + id
			return text
		}, nil)
	}
}

func TestOpeningADestinationShowsItsTabAndHandsItsScopeOnce(t *testing.T) {
	var open func(home.Destination)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		visible := core.NewSignal(cx, false)
		open = func(d home.Destination) {
			home.Open(cx, d)
			visible.Set(true)
		}
		return core.Show{When: visible.Get, Then: func(cx *core.Scope) core.Node { return community.New(cx) }}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))
	app.Post(func() { open(home.SavedReply) })
	app.WaitFor("shown-"+home.TabReplies, 5*time.Second)
	if v, ok := home.Take(home.CategoryDictionary); ok {
		t.Errorf("the dictionary gallery took %+v", v)
	}
	v, ok := home.Take(home.CategoryReply)
	if !ok || v.Scope != home.ScopeSaved {
		t.Fatalf("the reply gallery took %+v, %v", v, ok)
	}
	if _, again := home.Take(home.CategoryReply); again {
		t.Error("the destination was handed out twice")
	}
	// The page on screen switches at once.
	app.Post(func() { open(home.PublishedDictionary) })
	app.WaitFor("shown-"+home.TabDictionaries, 5*time.Second)
	if v, ok := home.Take(home.CategoryDictionary); !ok || v.Scope != home.ScopeMine {
		t.Errorf("the dictionary gallery took %+v, %v", v, ok)
	}
}

func TestATabTheFrameDoesNotOfferFallsBackToTheFirst(t *testing.T) {
	shell.RequestTab(community.ID, "no-such-tab")
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return community.New(cx) }, nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))
	app.WaitFor("shown-"+home.TabSkins, 5*time.Second)
}
