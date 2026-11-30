package about

import (
	"context"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about/locales"
	"msime/settings-nsgo/internal/rust"
)

// Notice methods: the console's app notices (GET /v1/notices, cached under the state directory for the server's minute) and the dismissal remembered on this device.
const (
	MethodNotices       = "notices"
	MethodNoticeDismiss = "notice_dismiss"
)

// Notice is one live console notice (client-services notices::Notice).
type Notice struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"`
}

// noticeFeed is the notices of this window, read once per connection as the Tauri window reads them when it opens; a dismissal takes one out for every page.
var noticeFeed struct {
	sync.Mutex
	client  *rust.Client
	items   []Notice
	loaded  bool
	loading bool
	waiters []func()
}

// loadNotices reads the feed once for c and calls done on each waiting banner's scope when it is in.
func loadNotices(c *rust.Client, directory, platform string, done func()) {
	noticeFeed.Lock()
	if noticeFeed.client != c {
		noticeFeed.client, noticeFeed.items, noticeFeed.loaded, noticeFeed.loading, noticeFeed.waiters = c, nil, false, false, nil
	}
	if noticeFeed.loaded {
		noticeFeed.Unlock()
		done()
		return
	}
	noticeFeed.waiters = append(noticeFeed.waiters, done)
	if noticeFeed.loading {
		noticeFeed.Unlock()
		return
	}
	noticeFeed.loading = true
	noticeFeed.Unlock()
	go func() {
		var value struct {
			Items []Notice `json:"items"`
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		// A failure shows nothing: a notice is never needed to use the settings.
		err := c.Call(ctx, MethodNotices, map[string]string{"directory": directory, "platform": platform}, &value)
		noticeFeed.Lock()
		if noticeFeed.client != c {
			noticeFeed.Unlock()
			return
		}
		if err == nil {
			noticeFeed.items = value.Items
		}
		noticeFeed.loaded, noticeFeed.loading = true, false
		waiters := noticeFeed.waiters
		noticeFeed.waiters = nil
		noticeFeed.Unlock()
		for _, w := range waiters {
			w()
		}
	}()
}

func currentNotices(c *rust.Client) []Notice {
	noticeFeed.Lock()
	defer noticeFeed.Unlock()
	if noticeFeed.client != c {
		return nil
	}
	return append([]Notice(nil), noticeFeed.items...)
}

func forgetNotice(c *rust.Client, id string) {
	noticeFeed.Lock()
	defer noticeFeed.Unlock()
	if noticeFeed.client != c {
		return
	}
	kept := noticeFeed.items[:0]
	for _, n := range noticeFeed.items {
		if n.ID != id {
			kept = append(kept, n)
		}
	}
	noticeFeed.items = kept
}

// NoticeBanner is the console's notices as dismissible cards above the desktop pages (notice-banner.tsx). Bodies are simple Markdown, shown as their text.
func NoticeBanner(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	client := rust.Use(cx)
	paths := hostenv.UsePaths(cx)
	if c.Mobile || client == nil || paths.StateDirectory == "" || !client.Has(MethodNotices) {
		return nil
	}
	items := core.NewSignalFunc(cx, currentNotices(client), func(a, b []Notice) bool { return false })
	loadNotices(client, paths.StateDirectory, c.Platform, func() {
		cx.Post(func() { items.Set(currentNotices(client)) })
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		list := items.Get()
		if len(list) == 0 {
			return nil
		}
		colors := ui.ColorsOf(cx)
		cards := make([]core.Node, 0, len(list))
		for _, n := range list {
			id := n.ID
			title := ui.Text(n.Title, 13, ui.Semibold, colors.Text)
			title.Role = core.RoleHeader
			head := []core.Node{core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{title,
				ui.Text(publishedDate(n.PublishedAt), 11, ui.Regular, colors.Muted)}}}
			head = append(head, ui.IconButton{Icon: lucide.X, Label: locales.DismissNotice(cx, n.Title), Size: 24, IconSize: 14, Tint: colors.Muted,
				TestID: "notice-dismiss-" + id, OnPress: func() {
					forgetNotice(client, id)
					items.Set(currentNotices(client))
					go func() {
						ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
						defer cancel()
						_ = client.Call(ctx, MethodNoticeDismiss, map[string]string{"directory": paths.StateDirectory, "id": id}, nil)
					}()
				}})
			body := ui.Text(n.Body, 12.5, ui.Regular, colors.Text)
			body.Style.LineHeight = 18
			cards = append(cards, core.View{TestID: "notice-" + id, Style: core.Style{Gap: 6, Padding: core.Symmetric(12, 14), CornerRadius: 12},
				StyleFunc: func() core.Style {
					return core.Style{Background: colors.Raised(), BorderColor: colors.Border(), BorderWidth: 1}
				},
				Children: []core.Node{core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignStart}, Children: head}, body}})
		}
		return core.View{TestID: "notices", Label: locales.NoticesLabel(cx), Style: core.Style{Gap: 8}, Children: cards}
	})
}

// publishedDate is an RFC 3339 time as a Chinese date, or "" when it does not parse.
func publishedDate(value string) string {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return ""
	}
	return t.Local().Format("2006年1月2日")
}
