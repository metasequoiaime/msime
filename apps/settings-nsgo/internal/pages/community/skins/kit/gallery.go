package kit

import (
	"context"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/community/skins/kit/locales"
	"msime/settings-nsgo/internal/rust"
)

// Item is one gallery entry, known by its publication id.
type Item interface{ ItemID() string }

// Page is one page of a listing.
type Page[T any] struct {
	Items   []T
	HasMore bool
}

// Source is how a gallery talks to the community: listing a page (category "" for all), reading one entry, rating, unpublishing one's own and reporting another's (nil hides 举报). Message words its failures. Every function but Message runs off the graph goroutine.
type Source[T Item] struct {
	List      func(ctx context.Context, offset int, search string, mine bool, category string) (Page[T], error)
	Detail    func(ctx context.Context, id string) (T, error)
	Rate      func(ctx context.Context, id string, stars int) error
	Unpublish func(ctx context.Context, id string) error
	Report    func(ctx context.Context, id, reason, detail string) error
	Message   func(cx *core.Scope, err error) string
}

// Gallery is a paged community listing with its open detail (useCommunityGallery): search, the 我的作品 scope and a category travel with every page, a newer request supersedes an older one, and a first page that fails leaves the list, scope and category as they were.
type Gallery[T Item] struct {
	cx  *core.Scope
	src Source[T]

	Items      *core.Signal[[]T]
	HasMore    *core.Signal[bool]
	ListBusy   *core.Signal[bool]
	DetailBusy *core.Signal[bool]
	ActionBusy *core.Signal[bool]
	Error      *core.Signal[string]
	SignIn     *core.Signal[bool]
	Selected   *core.Signal[*T]
	Notice     *core.Signal[string]
	Mine       *core.Signal[bool]
	Category   *core.Signal[string]
	Search     *core.Signal[string]
	// ConfirmUnpublish is the open question before one's own entry is taken down.
	ConfirmUnpublish *core.Signal[bool]

	activeSearch, activeCategory string
	activeMine                   bool
	nextOffset                   int
	listGen, detailGen           int
}

func never[T any](T, T) bool { return false }

// NewGallery starts a gallery on its first page.
func NewGallery[T Item](cx *core.Scope, src Source[T], mine bool) *Gallery[T] {
	g := &Gallery[T]{cx: cx, src: src,
		Items: core.NewSignalFunc[[]T](cx, nil, never), HasMore: core.NewSignal(cx, false), ListBusy: core.NewSignal(cx, true),
		DetailBusy: core.NewSignal(cx, false), ActionBusy: core.NewSignal(cx, false), Error: core.NewSignal(cx, ""), SignIn: core.NewSignal(cx, false),
		Selected: core.NewSignalFunc[*T](cx, nil, never), Notice: core.NewSignal(cx, ""), Mine: core.NewSignal(cx, mine),
		Category: core.NewSignal(cx, ""), Search: core.NewSignal(cx, ""), ConfirmUnpublish: core.NewSignal(cx, false), activeMine: mine}
	g.RequestList("", false)
	return g
}

func (g *Gallery[T]) fail(err error) {
	g.Error.Set(g.src.Message(g.cx, err))
	g.SignIn.Set(NeedsSignIn(err))
}

// RequestList reads the first page for query, or the next page of the current listing when more is set.
func (g *Gallery[T]) RequestList(query string, more bool) {
	g.request(query, more, g.Mine.GetUntracked(), g.Category.GetUntracked())
}

func (g *Gallery[T]) request(query string, more, mine bool, category string) {
	g.listGen++
	gen := g.listGen
	offset := 0
	if more {
		offset = g.nextOffset
		query, mine, category = g.activeSearch, g.activeMine, g.activeCategory
	}
	g.ListBusy.Set(true)
	g.Error.Set("")
	g.SignIn.Set(false)
	var page Page[T]
	rust.Do(g.cx, func(ctx context.Context) error {
		var err error
		page, err = g.src.List(ctx, offset, query, mine, category)
		return err
	}, func(err error) {
		if gen != g.listGen {
			return
		}
		g.ListBusy.Set(false)
		if err != nil {
			g.fail(err)
			if !more {
				g.Mine.Set(g.activeMine)
				g.Category.Set(g.activeCategory)
			}
			return
		}
		items := page.Items
		if more {
			items = appendUnique(g.Items.GetUntracked(), page.Items)
		} else {
			g.activeSearch, g.activeMine, g.activeCategory = query, mine, category
		}
		g.Items.Set(items)
		g.nextOffset = offset + len(page.Items)
		g.HasMore.Set(page.HasMore)
	})
}

func appendUnique[T Item](current, incoming []T) []T {
	seen := map[string]bool{}
	for _, it := range current {
		seen[it.ItemID()] = true
	}
	out := append([]T(nil), current...)
	for _, it := range incoming {
		if !seen[it.ItemID()] {
			seen[it.ItemID()] = true
			out = append(out, it)
		}
	}
	return out
}

// ChangeMine switches between every entry and one's own.
func (g *Gallery[T]) ChangeMine(mine bool) {
	g.Mine.Set(mine)
	g.request(g.activeSearch, false, mine, g.activeCategory)
}

// ChangeCategory filters by category, "" for all.
func (g *Gallery[T]) ChangeCategory(category string) {
	g.Category.Set(category)
	g.request(g.activeSearch, false, g.activeMine, category)
}

// Reload reads the current listing's first page again.
func (g *Gallery[T]) Reload() { g.request(g.activeSearch, false, g.activeMine, g.activeCategory) }

// Open shows item's detail at once and reads its full entry.
func (g *Gallery[T]) Open(item T) {
	g.detailGen++
	gen := g.detailGen
	g.Selected.Set(&item)
	g.DetailBusy.Set(true)
	g.Error.Set("")
	g.SignIn.Set(false)
	g.Notice.Set("")
	g.ConfirmUnpublish.Set(false)
	var full T
	rust.Do(g.cx, func(ctx context.Context) error {
		var err error
		full, err = g.src.Detail(ctx, item.ItemID())
		return err
	}, func(err error) {
		if gen != g.detailGen {
			return
		}
		g.DetailBusy.Set(false)
		if err != nil {
			g.fail(err)
			return
		}
		g.Selected.Set(&full)
	})
}

// CloseDetail goes back to the list, unless an action is running.
func (g *Gallery[T]) CloseDetail() {
	if g.ActionBusy.GetUntracked() {
		return
	}
	g.detailGen++
	g.Selected.Set(nil)
	g.DetailBusy.Set(false)
	g.Error.Set("")
	g.SignIn.Set(false)
	g.ConfirmUnpublish.Set(false)
}

// ReplaceSelected puts an updated entry in the detail and its card.
func (g *Gallery[T]) ReplaceSelected(updated T) {
	g.Selected.Set(&updated)
	items := append([]T(nil), g.Items.GetUntracked()...)
	for i, it := range items {
		if it.ItemID() == updated.ItemID() {
			items[i] = updated
		}
	}
	g.Items.Set(items)
}

// ActionOptions shape one action: clear the notice first, a failure that is not an error (ignored), and what else a failure does.
type ActionOptions struct {
	ClearNotice bool
	Ignore      func(error) bool
	OnError     func(error)
}

// Run runs one action, one at a time: work off the graph goroutine, then on success, both posting back; a failure shows in the gallery's error unless ignored.
func (g *Gallery[T]) Run(work func(ctx context.Context) error, then func(), opts ActionOptions) {
	if g.ActionBusy.GetUntracked() {
		return
	}
	g.ActionBusy.Set(true)
	g.SignIn.Set(false)
	g.Error.Set("")
	if opts.ClearNotice {
		g.Notice.Set("")
	}
	rust.Do(g.cx, work, func(err error) {
		g.ActionBusy.Set(false)
		if err == nil {
			if then != nil {
				then()
			}
			return
		}
		if opts.Ignore == nil || !opts.Ignore(err) {
			g.fail(err)
		}
		if opts.OnError != nil {
			opts.OnError(err)
		}
	})
}

// Rate gives the open entry stars and reads it again.
func (g *Gallery[T]) Rate(stars int) {
	sel := g.Selected.GetUntracked()
	if sel == nil {
		return
	}
	id := (*sel).ItemID()
	var updated T
	g.Run(func(ctx context.Context) error {
		if err := g.src.Rate(ctx, id, stars); err != nil {
			return err
		}
		var err error
		updated, err = g.src.Detail(ctx, id)
		return err
	}, func() {
		g.Selected.Set(&updated)
		g.Notice.Set(locales.Rated(g.cx, strconv.Itoa(stars)))
	}, ActionOptions{})
}

// Update applies an owner's edit to the open entry and its card.
func (g *Gallery[T]) Update(edit func(ctx context.Context, id string) (T, error), notice string) {
	sel := g.Selected.GetUntracked()
	if sel == nil {
		return
	}
	id := (*sel).ItemID()
	var updated T
	g.Run(func(ctx context.Context) error {
		var err error
		updated, err = edit(ctx, id)
		return err
	}, func() {
		g.ReplaceSelected(updated)
		g.Notice.Set(notice)
	}, ActionOptions{ClearNotice: true})
}

// Unpublish takes the open entry down, closes it and reads the list again.
func (g *Gallery[T]) Unpublish(notice string) {
	sel := g.Selected.GetUntracked()
	if sel == nil {
		return
	}
	id := (*sel).ItemID()
	g.Run(func(ctx context.Context) error { return g.src.Unpublish(ctx, id) }, func() {
		g.detailGen++
		g.Selected.Set(nil)
		g.ConfirmUnpublish.Set(false)
		g.Notice.Set(notice)
		g.Reload()
	}, ActionOptions{})
}

// Report files a report on the open entry; done hears whether the server accepted it, so the form can close.
func (g *Gallery[T]) Report(reason, detail string, done func(bool)) {
	sel := g.Selected.GetUntracked()
	if sel == nil || g.src.Report == nil {
		done(false)
		return
	}
	id := (*sel).ItemID()
	ok := false
	g.Run(func(ctx context.Context) error { return g.src.Report(ctx, id, reason, detail) }, func() {
		ok = true
		g.Notice.Set(locales.Reported(g.cx))
		done(true)
	}, ActionOptions{ClearNotice: true, OnError: func(error) {
		if !ok {
			done(false)
		}
	}})
}

// CanReport reports whether the gallery files reports.
func (g *Gallery[T]) CanReport() bool { return g.src.Report != nil }

// Blocked follows a block of the open entry's author: close the detail, say so and read the list again, which no longer lists that author's work.
func (g *Gallery[T]) Blocked(notice string) {
	g.CloseDetail()
	g.Notice.Set(notice)
	g.Reload()
}
