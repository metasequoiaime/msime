// Package blockedauthors is the 已屏蔽的作者 settings page (route settings:blocked-authors; pages/blocked-authors-page.tsx and CommunityBlockedAuthors of community-block.tsx): the authors the signed-in 水杉 account blocked, the latest first, each with the day it was blocked and 取消屏蔽. Phones open it from 我的 › 隐私, desktops from 关于 › 许可与隐私. Blocks only count for a signed-in account, never the device's anonymous one, so a list that needs a sign-in asks for it.
package blockedauthors

import (
	"context"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/blockedauthors/locales"
	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the page's route id.
const ID = "blocked-authors"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.UserX, New: New})
}

// Offered reports whether this host blocks community authors: it has the community service and an account to ask whether one is signed in (useCommunityBlocksValue).
func Offered(c *rust.Client) bool { return c != nil && c.Has("community") && c.Has("account") }

// Block is one blocked author (CommunityBlock): id is the block's, which undoes it, not the author's account.
type Block struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
}

// Day writes when a block was made as the local yyyy-MM-dd (communityBlockDay); "" for a time it cannot read.
func Day(createdAt string) string {
	t, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return ""
	}
	return t.Local().Format("2006-01-02")
}

type page struct {
	cx     *core.Scope
	client *rust.Client
	where  kit.Where

	items      *core.Signal[[]Block]
	loaded     *core.Signal[bool]
	loadFailed *core.Signal[bool]
	signIn     *core.Signal[bool]
	failure    *core.Signal[string]
	removing   *core.Signal[map[string]bool]
}

// New builds the page; every visit reads the list again.
func New(cx *core.Scope) core.Node {
	client := rust.Use(cx)
	if !Offered(client) {
		return core.View{TestID: "blocked-authors"}
	}
	p := &page{cx: cx, client: client, where: kit.WhereOf(hostenv.UsePaths(cx)),
		items:      core.NewSignalFunc[[]Block](cx, nil, func(a, b []Block) bool { return false }),
		loaded:     core.NewSignal(cx, false),
		loadFailed: core.NewSignal(cx, false),
		signIn:     core.NewSignal(cx, false),
		failure:    core.NewSignal(cx, ""),
		removing:   core.NewSignalFunc(cx, map[string]bool{}, func(a, b map[string]bool) bool { return false }),
	}
	p.load()
	return core.View{TestID: "blocked-authors", Style: core.Style{Gap: 12}, Children: []core.Node{core.Dynamic(p.view)}}
}

// load reads the list. A list read before stays when a later read fails; a cancelled read says nothing.
func (p *page) load() {
	p.loadFailed.Set(false)
	p.signIn.Set(false)
	var list []Block
	rust.Do(p.cx, func(ctx context.Context) error {
		return kit.Call(ctx, p.client, p.where, map[string]any{"operation": "block_list"}, &list)
	}, func(err error) {
		if err != nil {
			if kit.Code(err) == "community_cancelled" {
				return
			}
			p.signIn.Set(kit.NeedsSignIn(err))
			p.loadFailed.Set(true)
			return
		}
		if list == nil {
			list = []Block{}
		}
		p.items.Set(list)
		p.loaded.Set(true)
	})
}

// unblock undoes one block; its row goes once the service accepted, and a failure keeps it with why.
func (p *page) unblock(b Block) {
	p.failure.Set("")
	p.signIn.Set(false)
	p.setRemoving(b.ID, true)
	rust.Do(p.cx, func(ctx context.Context) error {
		return kit.Call(ctx, p.client, p.where, map[string]any{"operation": "unblock", "id": b.ID}, nil)
	}, func(err error) {
		p.setRemoving(b.ID, false)
		if err != nil {
			if m := kit.BlockMessage(p.cx, err, false); m != "" {
				p.failure.Set(m)
			}
			p.signIn.Set(kit.NeedsSignIn(err))
			return
		}
		var kept []Block
		for _, it := range p.items.GetUntracked() {
			if it.ID != b.ID {
				kept = append(kept, it)
			}
		}
		if kept == nil {
			kept = []Block{}
		}
		p.items.Set(kept)
	})
}

func (p *page) setRemoving(id string, on bool) {
	next := map[string]bool{}
	for k, v := range p.removing.GetUntracked() {
		next[k] = v
	}
	if on {
		next[id] = true
	} else {
		delete(next, id)
	}
	p.removing.Set(next)
}

func (p *page) view(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	if !p.loaded.Get() {
		if !p.loadFailed.Get() {
			return ui.Text(locales.Loading(cx), 13, ui.Regular, colors.Muted)
		}
		if p.signIn.Get() {
			return kit.Feedback(cx, func() string { return locales.SignInRequired(cx) }, func() bool { return true }, "blocks-error")
		}
		return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			kit.Text(cx, func() string { return locales.LoadError(cx) }, "blocks-error", true),
			ui.Button{Text: locales.Retry(cx), Variant: ui.ButtonSecondary, TestID: "blocks-retry", OnPress: p.load},
		}}
	}
	items := p.items.Get()
	if len(items) == 0 {
		t := ui.Text(locales.Empty(cx), 13, ui.Regular, colors.Muted)
		t.TestID = "blocks-empty"
		return t
	}
	rows := make([]core.Node, 0, len(items))
	for _, b := range items {
		block := b
		rows = append(rows, row.Row{Title: block.Name, Status: func() string { return Day(block.CreatedAt) }, TestID: "block-" + block.ID,
			Control: ui.Button{Text: locales.Unblock(cx), Label: locales.UnblockLabel(cx, block.Name), Variant: ui.ButtonSecondary, TestID: "unblock-" + block.ID,
				Disabled: func() bool { return p.removing.Get()[block.ID] }, OnPress: func() { p.unblock(block) }}})
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		kit.Feedback(cx, p.failure.Get, p.signIn.Get, "blocks-error"),
		row.Group{Rows: rows, TestID: "blocks"},
	}}
}
