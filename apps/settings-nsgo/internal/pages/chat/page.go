// Package chat is the AI 对话 settings page (route settings:chat, under AI 辅助): a conversation with the account's chat service for trying the keyboard while typing (packages/ui/src/chat). Replies stream in through the account_chat_stream job, whose job.delta events the page shows as they arrive; 停止 cancels it through account_chat_cancel and keeps what already came.
//
// The phones' setup chip of the React touch page (open the system keyboard settings while 水杉 is not enabled or not current) belongs to the home tab's onboarding, which stays native; the page here keeps the conversation.
package chat

import (
	"context"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	uichat "github.com/nsgo-dev/nsgo/ui/chat"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/chat/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/banner"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the page's route id.
const ID = "chat"

// The core methods: the account's chat models ({operation:"chat_models"} of account) and the streamed chat.
const (
	MethodAccount = "account"
	MethodStream  = "account_chat_stream"
)

// AccountRoute is where signing in happens.
const AccountRoute = "settings:account"

// The account error codes the page tells apart.
const (
	codeUnauthorized = "account_unauthorized"
	codeCancelled    = "account_cancelled"
)

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.MessagesSquare, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// turn is one message shown.
type turn struct {
	id      int
	role    string
	content string
}

// page is the conversation's state; it lives as long as the page is shown, as the React page's useChatConversation.
type page struct {
	cx     *core.Scope
	client *rust.Client
	// owner cancels the reply streaming when the page goes, also one whose job.start was still in flight.
	owner *rust.Owner
	touch bool
	// account is the session part of every request: the desktop account directory or the phone's session store.
	account map[string]any

	messages *core.Signal[[]turn]
	draft    *core.Signal[string]
	model    *core.Signal[string]
	loaded   *core.Signal[bool]
	loading  *core.Signal[bool]
	sending  *core.Signal[bool]
	problem  *core.Signal[string]
	login    *core.Signal[bool]
	// job is the reply streaming now, and text what it streamed so far.
	job     *core.Signal[*rust.Job]
	text    func() string
	confirm *core.Signal[bool]

	generation int
	nextID     int
	modelsRun  int
	// stop is a stop pressed before the job's handle came back; queued a message sent while a reply ran, sent once that reply stopped.
	stop   bool
	queued string
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	env := hostenv.Use(cx)
	p := &page{cx: cx, client: rust.Use(cx), owner: rust.NewOwner(cx), touch: c.Mobile || env.Mobile, account: map[string]any{},
		messages: core.NewSignalFunc[[]turn](cx, nil, nil), draft: core.NewSignal(cx, ""), model: core.NewSignal(cx, ""),
		loaded: core.NewSignal(cx, false), loading: core.NewSignal(cx, false), sending: core.NewSignal(cx, false),
		problem: core.NewSignal(cx, ""), login: core.NewSignal(cx, false), job: core.NewSignalFunc[*rust.Job](cx, nil, nil),
		confirm: core.NewSignal(cx, false)}
	if dir := hostenv.UsePaths(cx).AccountDirectory; dir != "" {
		p.account["directory"] = dir
	} else if env.SessionStore != 0 {
		p.account["session_store"] = env.SessionStore
	}
	if p.client == nil || len(p.account) == 0 || !p.client.Has(MethodStream) {
		return core.View{TestID: "chat", Style: core.Style{Gap: 12}, Children: []core.Node{
			banner.Banner{Kind: banner.Warning, Text: func() string { return locales.NoAccount(cx) }, TestID: "chat-unavailable"}}}
	}
	p.loadModels()
	height := core.Pt(560)
	if p.touch {
		height = core.Pt(520)
	}
	return core.View{TestID: "chat", Style: core.Style{Gap: 12}, Children: []core.Node{
		p.header(cx),
		core.Show{When: func() bool { return p.login.Get() && p.canLogin() }, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{
				ui.Button{Text: locales.Login(cx), Variant: ui.ButtonPrimary, TestID: "chat-login", OnPress: p.openLogin}}}
		}},
		core.Show{When: func() bool { return p.problem.Get() != "" }, Then: p.problemBanner},
		core.View{Style: core.Style{Height: height, Gap: 8}, Children: []core.Node{p.transcript(cx), p.composer(cx)}},
		p.dialog(cx),
	}}
}

func (p *page) canLogin() bool {
	_, ok := shell.Lookup("account")
	return ok
}

func (p *page) openLogin() { shell.Navigate(p.cx, AccountRoute) }

// request is the session part plus the members of one call.
func (p *page) request(members map[string]any) map[string]any {
	out := make(map[string]any, len(p.account)+len(members))
	for k, v := range p.account {
		out[k] = v
	}
	for k, v := range members {
		out[k] = v
	}
	return out
}

// loadModels reads the chat models; the page always uses the server's default model, which the server replaces with a fallback when it fails.
func (p *page) loadModels() {
	if p.loading.GetUntracked() {
		return
	}
	p.modelsRun++
	run := p.modelsRun
	p.loading.Set(true)
	p.problem.Set("")
	p.login.Set(false)
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		DefaultModel string `json:"defaultModel"`
	}
	params := p.request(map[string]any{"action": map[string]any{"operation": "chat_models"}})
	rust.Do(p.cx, func(ctx context.Context) error {
		return p.client.Call(ctx, MethodAccount, params, &out)
	}, func(err error) {
		if run != p.modelsRun {
			return
		}
		p.loading.Set(false)
		if err != nil {
			code := codeOf(err)
			p.login.Set(code == codeUnauthorized)
			p.problem.Set(chatError(p.cx, code))
			return
		}
		p.loaded.Set(true)
		p.model.Set(out.DefaultModel)
	})
}

func (p *page) history() []Message {
	ts := p.messages.GetUntracked()
	out := make([]Message, len(ts))
	for i, t := range ts {
		out[i] = Message{Role: t.role, Content: t.content}
	}
	return out
}

func (p *page) add(role, content string) {
	p.nextID++
	p.messages.Set(append(append([]turn(nil), p.messages.GetUntracked()...), turn{id: p.nextID, role: role, content: content}))
}

// send adds the draft to the conversation and asks for a reply; while a reply runs it stops it first and sends once it stopped.
func (p *page) send() {
	content := strings.TrimSpace(p.draft.GetUntracked())
	if content == "" {
		return
	}
	if p.login.GetUntracked() {
		p.openLogin()
		return
	}
	if p.model.GetUntracked() == "" {
		return
	}
	// A message over the bound is refused before it joins the conversation, or every retry would carry it and fail again.
	if len(content) > MaxMessageBytes {
		p.problem.Set(locales.TooLong(p.cx))
		return
	}
	p.draft.Set("")
	if p.sending.GetUntracked() {
		p.queued = content
		p.cancel()
		return
	}
	p.add(RoleUser, content)
	p.reply(p.history())
}

// reply streams the answer to history.
func (p *page) reply(history []Message) {
	if p.sending.GetUntracked() {
		return
	}
	p.generation++
	gen := p.generation
	p.stop = false
	p.sending.Set(true)
	p.problem.Set("")
	params := p.request(map[string]any{"messages": Request(history), "model": p.model.GetUntracked()})
	var out struct {
		Content string `json:"content"`
	}
	cx := p.cx
	rust.Do(cx, func(ctx context.Context) error {
		job, err := p.owner.Start(p.client, MethodStream, params)
		if err != nil {
			return err
		}
		cx.Post(func() {
			if gen != p.generation {
				go cancelJob(job)
				return
			}
			p.text = job.Text(cx)
			p.job.Set(job)
			if p.stop {
				go cancelJob(job)
			}
		})
		return job.Wait(ctx, &out)
	}, func(err error) {
		if gen != p.generation {
			return
		}
		partial := ""
		if p.text != nil {
			partial = p.text()
		}
		p.text = nil
		p.job.Set(nil)
		p.sending.Set(false)
		code := codeOf(err)
		switch {
		case err == nil:
			p.add(RoleAssistant, out.Content)
		case p.stop || code == codeCancelled || code == rust.CodeCancelled:
			// What came before the stop stays, as the stream delivered it.
			if strings.TrimSpace(partial) != "" {
				p.add(RoleAssistant, partial)
			}
		default:
			p.login.Set(code == codeUnauthorized)
			p.problem.Set(chatError(cx, code))
		}
		if q := p.queued; q != "" {
			p.queued = ""
			p.add(RoleUser, q)
			p.reply(p.history())
		}
	})
}

// cancel stops the reply streaming now.
func (p *page) cancel() {
	if !p.sending.GetUntracked() {
		return
	}
	p.stop = true
	if job := p.job.GetUntracked(); job != nil {
		go cancelJob(job)
	}
}

// retry asks again for the reply to the last message, when it is the user's.
func (p *page) retry() {
	ts := p.messages.GetUntracked()
	if p.sending.GetUntracked() || p.model.GetUntracked() == "" || len(ts) == 0 || ts[len(ts)-1].role != RoleUser {
		return
	}
	p.reply(p.history())
}

// clear empties the conversation, stopping a reply.
func (p *page) clear() {
	p.queued = ""
	p.cancel()
	p.generation++
	p.text = nil
	p.job.Set(nil)
	p.sending.Set(false)
	p.messages.Set(nil)
	p.problem.Set("")
}

func cancelJob(job *rust.Job) {
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	_, _ = job.Cancel(ctx)
}

func codeOf(err error) string {
	if e, ok := err.(*rust.Error); ok {
		return e.Code
	}
	return ""
}

// chatError is the line for a failure (chat-errors.ts).
func chatError(cx *core.Scope, code string) string {
	switch code {
	case codeUnauthorized:
		return locales.ErrorUnauthorized(cx)
	case "account_invalid", "account_too_large":
		return locales.ErrorInvalid(cx)
	case "account_rate_limited":
		return locales.ErrorRateLimited(cx)
	case "account_unavailable", "account_busy":
		return locales.ErrorUnavailable(cx)
	}
	return locales.ErrorNetwork(cx)
}

func (p *page) header(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	title := locales.Heading(cx)
	if p.touch {
		title = locales.HeadingTouch(cx)
	}
	heading := ui.Text(title, 15, ui.Medium, colors.Text)
	heading.Role = core.RoleHeader
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
		heading,
		row.Help{Title: title, Paragraphs: []string{locales.HeadingHelp(cx)}, TestID: "chat-help"},
		core.View{Style: core.Style{FlexGrow: 1}},
		ui.Button{Text: locales.NewConversation(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "chat-new",
			Disabled: func() bool { return len(p.messages.Get()) == 0 && p.draft.Get() == "" },
			OnPress: func() {
				if len(p.messages.GetUntracked()) == 0 {
					p.clear()
					p.draft.Set("")
					return
				}
				p.confirm.Set(true)
			}},
	}}
}

func (p *page) problemBanner(cx *core.Scope) core.Node {
	// The retry follows the conversation: before the default model came it loads it; after, it asks again for the last reply, while the last message is the user's.
	retryable := core.NewMemo(cx, func() bool {
		if p.login.Get() {
			return false
		}
		ts := p.messages.Get()
		return !p.loaded.Get() || (len(ts) > 0 && ts[len(ts)-1].role == RoleUser)
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		var actions []banner.Action
		if retryable.Get() {
			actions = append(actions, banner.Action{Label: locales.Retry(cx), TestID: "chat-retry", OnPress: func() {
				if p.loaded.GetUntracked() {
					p.retry()
				} else {
					p.loadModels()
				}
			}})
		}
		return banner.Banner{Kind: banner.Error, Text: p.problem.Get, Actions: actions, TestID: "chat-problem"}
	})
}

// transcript is the conversation: the empty state, the messages, and the reply streaming in.
func (p *page) transcript(cx *core.Scope) core.Node {
	state := uichat.NewConversationState(cx)
	colors := ui.ColorsOf(cx)
	return uichat.Conversation{State: state, JumpLabel: locales.Jump(cx), TestID: "chat-transcript", Children: []core.Node{
		core.Show{When: func() bool { return len(p.messages.Get()) == 0 && !p.sending.Get() && p.problem.Get() == "" }, Then: func(cx *core.Scope) core.Node {
			title, text := locales.EmptyTitle(cx), locales.EmptyText(cx)
			if p.touch {
				title, text = locales.EmptyTouchTitle(cx), locales.EmptyTouchText(cx)
			}
			if p.touch && p.login.Get() {
				title, text = locales.LoginTouchTitle(cx), locales.LoginTouchText(cx)
			}
			body := ui.Text(text, 12.5, ui.Regular, colors.Muted)
			body.Style.TextAlign = core.TextAlignCenter
			return core.View{TestID: "chat-empty", Style: core.Style{AlignItems: core.AlignCenter, Gap: 6, Padding: core.All(24)}, Children: []core.Node{
				ui.Icon(lucide.MessagesSquare, 28, colors.Muted),
				ui.Text(title, 14, ui.Medium, colors.Text),
				body,
			}}
		}},
		core.Each(p.messages.Get, func(t turn) int { return t.id }, func(cx *core.Scope, t func() turn, _ func() int) core.Node {
			m := core.Untracked(cx, t)
			if m.role == RoleUser {
				return uichat.Message{Outgoing: true, Children: []core.Node{uichat.Bubble{Children: []core.Node{
					core.Text{Content: m.content, Style: ui.TypeBody, Selectable: core.SelectableOn, TestID: "chat-user",
						StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} }}}}}}
			}
			return uichat.Message{Children: []core.Node{
				ui.TextView{Markdown: m.content, Selectable: true, TestID: "chat-reply"},
				uichat.Actions{Text: func() string { return m.content }},
			}}
		}),
		core.Show{When: p.sending.Get, Then: func(cx *core.Scope) core.Node {
			return core.Dynamic(func(cx *core.Scope) core.Node {
				job := p.job.Get()
				if job == nil {
					return pending(cx)
				}
				text := job.Text(cx)
				return core.Show{When: func() bool { return text() != "" }, Else: pending, Then: func(cx *core.Scope) core.Node {
					return uichat.Message{Children: []core.Node{
						ui.TextView{MarkdownFunc: text, Options: textview.Options{Streaming: true}, TestID: "chat-streaming"},
					}}
				}}
			})
		}},
	}}
}

func pending(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	t := ui.Text(locales.Pending(cx), 12.5, ui.Regular, colors.Muted)
	t.TestID = "chat-pending"
	t.LiveRegion = core.LiveRegionPolite
	return t
}

func (p *page) composer(cx *core.Scope) core.Node {
	placeholder := locales.Placeholder(cx)
	if p.touch {
		placeholder = locales.PlaceholderTouch(cx)
	}
	return uichat.Composer{Draft: p.draft.Get, OnDraftChange: p.draft.Set, Label: locales.ComposerLabel(cx), Placeholder: placeholder,
		SendLabel: locales.Send(cx), StopLabel: locales.Stop(cx), Running: p.sending.Get, OnSend: p.send, OnStop: p.cancel,
		SendDisabled: func() bool { return !p.login.Get() && p.model.Get() == "" },
		Footer: func(cx *core.Scope) core.Node {
			colors := ui.ColorsOf(cx)
			t := ui.Text(locales.Footer(cx), 11.5, ui.Regular, colors.Muted)
			t.TestID = "chat-footer"
			return t
		}, TestID: "chat-composer"}
}

func (p *page) dialog(cx *core.Scope) core.Node {
	return core.Show{When: p.confirm.Get, Then: func(cx *core.Scope) core.Node {
		return ui.AlertDialog{Open: p.confirm.Get, TestID: "chat-new-confirm",
			OnOpenChange: func(open bool, _ base.Reason) { p.confirm.Set(open) },
			Title:        locales.NewTitle(cx), Description: locales.NewMessage(cx),
			Actions: []ui.AlertAction{
				{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "chat-new-cancel"},
				{Text: locales.NewConfirm(cx), Variant: ui.ButtonPrimary, TestID: "chat-new-yes", OnPress: p.clear},
			}}
	}}
}
