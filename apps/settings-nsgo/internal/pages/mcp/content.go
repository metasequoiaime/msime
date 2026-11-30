package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/mcp/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/banner"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// The core's MCP methods (ffi/mcp.rs): mcp_status reads msime-mcp beside the settings app and each writable assistant's configuration; mcp_install writes the entry into one, as a job since it reads and writes files.
const (
	MethodStatus  = "mcp_status"
	MethodInstall = "mcp_install"
)

// CodeEntryExists is mcp_install's answer when the assistant already has another msime entry and replace was not set.
const CodeEntryExists = "mcp_entry_exists"

// flagsKey remembers the permissions the user last chose, across openings of the settings (use-mcp-connect-state.ts).
const flagsKey = "msime.mcp.flags"

// copiedFor is how long a copy button says 已复制.
const copiedFor = 1600 * time.Millisecond

// Available reports whether this host can connect assistants: the core offers mcp_status (every target builds it; the phones list the page only when their host reports MCP, see caps.Page).
func Available(cx *core.Scope) bool {
	c := rust.Use(cx)
	return c != nil && c.Has(MethodStatus)
}

// runtimeOptions is the runtime options document the entry points msime-mcp at: MSIME_IBUS_OPTIONS when it is absolute, else the HostOptions the launcher passed, as the Tauri shell resolves its RuntimeOptionsState path. "" before the input method is set up.
func runtimeOptions(cx *core.Scope) string {
	if p := os.Getenv("MSIME_IBUS_OPTIONS"); filepath.IsAbs(p) {
		return p
	}
	return hostenv.Use(cx).HostOptions
}

// connect is the 连接 AI 助手 group's state.
type connect struct {
	cx      *core.Scope
	client  *rust.Client
	options string

	server     *core.Signal[*Status]
	loadFailed *core.Signal[bool]
	tab        *core.Signal[string]
	preferred  *core.Persisted[[]string]
	// drafts are the permissions the user changed on a connected assistant's tab, until they are written.
	drafts *core.Signal[map[string][]string]
	busy   *core.Signal[string]
	result *core.Signal[string]
	copied *core.Signal[string]
	// confirm is the question waiting for an answer, nil while none.
	confirm *core.Signal[*question]
	loads   int
	copies  int
}

// question is a confirmation before a write: granting the permissions, or replacing another msime entry.
type question struct {
	title, message, confirm string
	yes                     func()
}

// Content is the 连接 AI 助手 group: the commands and configurations that register msime-mcp with an assistant, one-step writing into the assistants whose configuration this host can edit, and the two permission switches. Both the AI page's 连接助手 tab and the phones' own page show it.
func Content(cx *core.Scope) core.Node {
	if !Available(cx) {
		return core.View{}
	}
	m := &connect{cx: cx, client: rust.Use(cx), options: runtimeOptions(cx),
		server: core.NewSignalFunc[*Status](cx, nil, nil), loadFailed: core.NewSignal(cx, false), tab: core.NewSignal(cx, AssistantClaudeCode),
		preferred: core.NewPersisted(cx, flagsKey, append([]string(nil), AllFlags...), core.PersistOptions{}),
		drafts:    core.NewSignalFunc(cx, map[string][]string{}, nil), busy: core.NewSignal(cx, ""), result: core.NewSignal(cx, ""),
		copied: core.NewSignal(cx, ""), confirm: core.NewSignalFunc[*question](cx, nil, nil)}
	m.refresh()
	return row.Group{Title: locales.Group(cx), Help: []string{locales.GroupHelp(cx)}, TestID: "mcp", Rows: []core.Node{
		core.Dynamic(m.body),
		m.dialog(cx),
	}}
}

func (m *connect) optionsParam() any {
	if m.options == "" {
		return nil
	}
	return m.options
}

// refresh reads the status again; an older read's answer is dropped.
func (m *connect) refresh() {
	m.loads++
	gen := m.loads
	var status Status
	rust.Do(m.cx, func(ctx context.Context) error {
		return m.client.Call(ctx, MethodStatus, map[string]any{"options": m.optionsParam()}, &status)
	}, func(err error) {
		if gen != m.loads {
			return
		}
		if err != nil {
			m.loadFailed.Set(true)
			return
		}
		m.loadFailed.Set(false)
		m.server.Set(&status)
	})
}

// tabs are the assistants with a command line, the terminal, the assistants this host writes into and the others' JSON, in that order.
func (m *connect) tabs(cx *core.Scope, s *Status) []ui.Option[string] {
	out := []ui.Option[string]{
		{Value: AssistantClaudeCode, Label: "Claude Code", TestID: "mcp-tab-claude-code"},
		{Value: AssistantCodex, Label: "Codex", TestID: "mcp-tab-codex"},
		{Value: "terminal", Label: locales.TabTerminal(cx), TestID: "mcp-tab-terminal"},
	}
	for _, c := range m.writable(s) {
		out = append(out, ui.Option[string]{Value: c.ID, Label: ClientNames[c.ID], TestID: "mcp-tab-" + c.ID})
	}
	return append(out, ui.Option[string]{Value: "json", Label: locales.TabOther(cx), TestID: "mcp-tab-json"})
}

// writable are the assistants the page writes into: the ones mcp_status lists, once the server is installed.
func (m *connect) writable(s *Status) []ClientStatus {
	if s == nil || !s.Installed || !m.client.Has(MethodInstall) {
		return nil
	}
	var out []ClientStatus
	for _, c := range s.Clients {
		if _, known := ClientNames[c.ID]; known {
			out = append(out, c)
		}
	}
	return out
}

// shown is the selected tab, the first when the selection is no longer offered.
func (m *connect) shown(cx *core.Scope, s *Status) string {
	tab := m.tab.Get()
	for _, o := range m.tabs(cx, s) {
		if o.Value == tab {
			return tab
		}
	}
	return AssistantClaudeCode
}

// clientOf is the writable assistant the tab shows, if it shows one.
func (m *connect) clientOf(s *Status, tab string) (ClientStatus, bool) {
	for _, c := range m.writable(s) {
		if c.ID == tab {
			return c, true
		}
	}
	return ClientStatus{}, false
}

// flags are the permissions shown: a connected assistant's own (or the user's change of them), else the ones the user prefers.
func (m *connect) flags(s *Status, tab string) []string {
	if c, ok := m.clientOf(s, tab); ok && c.Configured {
		if d, ok := m.drafts.Get()[c.ID]; ok {
			return d
		}
		return KnownFlags(c.Flags)
	}
	return KnownFlags(m.preferred.Get())
}

func (m *connect) setFlag(s *Status, tab, flag string, on bool) {
	if c, ok := m.clientOf(s, tab); ok && c.Configured {
		next := map[string][]string{}
		for k, v := range m.drafts.GetUntracked() {
			next[k] = v
		}
		next[c.ID] = ToggleFlag(core.Untracked(m.cx, func() []string { return m.flags(s, tab) }), flag, on)
		m.drafts.Set(next)
	}
	_ = m.preferred.Set(ToggleFlag(core.Untracked(m.cx, m.preferred.Get), flag, on))
}

func (m *connect) instructions(cx *core.Scope) Instructions {
	return Instructions{Intro: locales.InstructionsIntro(cx), Tools: locales.InstructionsTools(cx), WindowsCall: locales.InstructionsWindowsCall(cx),
		Quote: locales.InstructionsQuote(cx), JSON: locales.InstructionsJSON(cx), Diagnose: locales.InstructionsDiagnose(cx),
		ToolName: locales.ToolName(cx), FilePath: locales.FilePath(cx), JSONArguments: locales.JsonArguments(cx)}
}

func (m *connect) body(cx *core.Scope) core.Node {
	var nodes []core.Node
	if m.loadFailed.Get() {
		nodes = append(nodes, banner.Banner{Kind: banner.Error, Text: func() string { return locales.LoadFailed(cx) }, TestID: "mcp-load-failed"})
	}
	s := m.server.Get()
	if s == nil {
		return column(nodes...)
	}
	if s.Config == nil {
		return column(append(nodes, note(cx, locales.NotInitialized(cx), "mcp-not-initialized"))...)
	}
	tab := m.shown(cx, s)
	flags := m.flags(s, tab)
	nodes = append(nodes, core.View{Style: core.Style{Padding: core.Symmetric(6, 12)}, Children: []core.Node{
		ui.Tabs[string]{Options: m.tabs(cx, s), Value: func() string { return m.shown(cx, m.server.Get()) },
			OnChange: func(v string) { m.tab.Set(v); m.result.Set("") }, Label: locales.AssistantLabel(cx)},
	}})
	switch tab {
	case AssistantClaudeCode, AssistantCodex:
		name := map[string]string{AssistantClaudeCode: "Claude Code", AssistantCodex: "Codex"}[tab]
		install := InstallCommand(tab, *s, flags)
		remove := RemoveCommand(tab)
		nodes = append(nodes, note(cx, locales.CliNote(cx, name), "mcp-cli-note"), m.code(cx, install, "mcp-command"),
			m.copyButton(cx, tab, locales.CopyCommand(cx), Text(install)),
			note(cx, locales.RemoveNote(cx), "mcp-remove-note"), m.code(cx, remove, "mcp-remove"),
			m.copyButton(cx, tab+"-remove", locales.CopyRemove(cx), Text(remove)))
	case "terminal":
		text := TerminalInstructions(m.instructions(cx), *s, flags)
		nodes = append(nodes, note(cx, locales.TerminalNote(cx), "mcp-terminal-note"), m.code(cx, text, "mcp-terminal"),
			m.copyButton(cx, "terminal", locales.CopyInstructions(cx), Text(text)))
	case "json":
		config := ConfigWithFlags(*s.Config, flags)
		nodes = append(nodes, note(cx, locales.JsonNote(cx), "mcp-json-note"), m.code(cx, []Token{{config, Plain}}, "mcp-json"),
			m.copyButton(cx, "json", locales.CopyConfig(cx), config))
	}
	if c, ok := m.clientOf(s, tab); ok {
		nodes = append(nodes, m.clientRows(cx, s, c, flags)...)
	}
	nodes = append(nodes, core.Show{When: func() bool { return m.result.Get() != "" }, Then: func(cx *core.Scope) core.Node {
		return note(cx, m.result.Get(), "mcp-result")
	}})
	nodes = append(nodes,
		switchrow.Row{Title: locales.AllowWrite(cx), Help: []string{locales.AllowWriteHelp(cx)}, Status: func() string { return FlagWrite }, TestID: "mcp-allow-write",
			Checked: func() bool { return hasFlag(m.flags(m.server.Get(), tab), FlagWrite) }, OnChange: func(on bool) { m.setFlag(s, tab, FlagWrite, on) }},
		switchrow.Row{Title: locales.AllowRead(cx), Help: []string{locales.AllowReadHelp(cx)}, Status: func() string { return FlagRead }, TestID: "mcp-allow-read",
			Checked: func() bool { return hasFlag(m.flags(m.server.Get(), tab), FlagRead) }, OnChange: func(on bool) { m.setFlag(s, tab, FlagRead, on) }},
		note(cx, locales.TrustNote(cx), "mcp-trust"))
	server := locales.Server(cx, s.Command)
	if !s.Installed {
		server = locales.ServerMissing(cx, s.Command)
	}
	nodes = append(nodes, note(cx, server, "mcp-server"))
	return column(nodes...)
}

// clientRows are a writable assistant's file, a notice when its entry differs from what the page would write, and the write button.
func (m *connect) clientRows(cx *core.Scope, s *Status, c ClientStatus, flags []string) []core.Node {
	name := ClientNames[c.ID]
	outdated := c.Configured && (c.Stale || !SameFlags(flags, KnownFlags(c.Flags)))
	path := locales.ClientNote(cx, c.Path, name)
	if c.Configured {
		path = locales.ClientConnected(cx, c.Path, name)
	}
	nodes := []core.Node{note(cx, path, "mcp-client-note")}
	if outdated {
		text := locales.FlagsNotice(cx, name)
		if c.Stale {
			text = locales.StaleNotice(cx, name, s.Command)
		}
		nodes = append(nodes, core.View{Style: core.Style{Padding: core.Symmetric(4, 12)}, Children: []core.Node{
			banner.Banner{Kind: banner.Warning, Text: func() string { return text }, TestID: "mcp-outdated"}}})
	}
	label := locales.Write(cx, name)
	if outdated {
		label = locales.Update(cx, name)
	}
	nodes = append(nodes, core.View{Style: core.Style{Direction: core.Row, Padding: core.Symmetric(6, 12)}, Children: []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			text := label
			if m.busy.Get() == c.ID {
				text = locales.Writing(cx)
			}
			return ui.Button{Text: text, Variant: ui.ButtonPrimary, Size: ui.SizeSmall, TestID: "mcp-write",
				Disabled: func() bool { return m.busy.Get() != "" || (c.Configured && !outdated) },
				OnPress:  func() { m.write(c.ID, flags) }}
		}),
	}})
	return nodes
}

// code shows tokens as a selectable monospace block, colored by kind.
func (m *connect) code(cx *core.Scope, tokens []Token, id string) core.Node {
	colors := ui.ColorsOf(cx)
	spans := make([]core.Span, len(tokens))
	for i, t := range tokens {
		kind := t.Kind
		spans[i] = core.Span{Content: t.Text, StyleFunc: func() core.Style {
			switch kind {
			case Program:
				return core.Style{Color: colors.Accent(), FontWeight: ui.Medium}
			case Flag:
				return core.Style{Color: colors.Warn()}
			case String:
				return core.Style{Color: colors.Up()}
			case Placeholder:
				return core.Style{Color: colors.Muted(), FontStyle: core.FontStyleItalic}
			}
			return core.Style{}
		}}
	}
	return core.View{Style: core.Style{Padding: core.Symmetric(4, 12)}, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.All(10), CornerRadius: ui.RadiusControl, BorderWidth: 1},
			StyleFunc: func() core.Style { return core.Style{Background: colors.Field(), BorderColor: colors.FieldBorder()} },
			Children: []core.Node{core.Text{Spans: spans, Selectable: core.SelectableOn, TestID: id,
				Style: core.Style{FontFamily: ui.Mono, FontSize: 12, LineHeight: 18}, StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} }}}},
	}}
}

// copyButton copies text and says 已复制 for a moment.
func (m *connect) copyButton(cx *core.Scope, key, label, text string) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Padding: core.Symmetric(2, 12)}, Children: []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			shown := label
			if m.copied.Get() == key {
				shown = locales.Copied(cx)
			}
			return ui.Button{Text: shown, Label: label, Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "mcp-copy-" + key, OnPress: func() {
				m.cx.SetClipboard(text)
				m.copies++
				gen := m.copies
				m.copied.Set(key)
				m.cx.AfterFunc(copiedFor, func() {
					if gen == m.copies {
						m.copied.Set("")
					}
				})
			}}
		}),
	}}
}

// grantMessage says what the permissions let the assistant do (mcpGrantMessage).
func grantMessage(cx *core.Scope, name string, flags []string) string {
	write, read := hasFlag(flags, FlagWrite), hasFlag(flags, FlagRead)
	var abilities []string
	if write {
		abilities = append(abilities, locales.GrantWrite(cx))
	}
	if read {
		abilities = append(abilities, locales.GrantRead(cx))
	}
	if write && read {
		abilities = append(abilities, locales.GrantBoth(cx))
	}
	return locales.GrantMessage(cx, name, strings.Join(abilities, locales.GrantSeparator(cx)))
}

// write asks before granting permissions, then writes the entry.
func (m *connect) write(id string, flags []string) {
	if m.busy.GetUntracked() != "" {
		return
	}
	cx := m.cx
	name := ClientNames[id]
	if len(flags) == 0 {
		m.install(id, false, flags)
		return
	}
	m.confirm.Set(&question{title: locales.GrantTitle(cx, name), message: grantMessage(cx, name, flags), confirm: locales.GrantConfirm(cx),
		yes: func() { m.install(id, false, flags) }})
}

// install runs mcp_install; an assistant with another msime entry is asked about before it is replaced.
func (m *connect) install(id string, replace bool, flags []string) {
	cx := m.cx
	name := ClientNames[id]
	m.busy.Set(id)
	m.result.Set("")
	params := map[string]any{"options": m.optionsParam(), "client": id, "flags": append([]string{}, flags...), "replace": replace}
	var outcome string
	rust.Do(cx, func(ctx context.Context) error {
		job, err := m.client.Start(ctx, MethodInstall, params)
		if err != nil {
			return err
		}
		return job.Wait(ctx, &outcome)
	}, func(err error) {
		m.busy.Set("")
		if err != nil {
			if code := codeOf(err); code == CodeEntryExists && !replace {
				m.confirm.Set(&question{title: locales.ReplaceTitle(cx, name), message: locales.ReplaceMessage(cx, name), confirm: locales.ReplaceConfirm(cx),
					yes: func() { m.install(id, true, flags) }})
				return
			}
			m.result.Set(failureMessage(cx, codeOf(err), name))
			return
		}
		next := map[string][]string{}
		for k, v := range m.drafts.GetUntracked() {
			if k != id {
				next[k] = v
			}
		}
		m.drafts.Set(next)
		switch outcome {
		case "unchanged":
			m.result.Set(locales.Unchanged(cx, name))
		case "updated":
			m.result.Set(locales.Updated(cx, name))
		default:
			m.result.Set(locales.Added(cx, name))
		}
		m.refresh()
	})
}

func codeOf(err error) string {
	if e, ok := err.(*rust.Error); ok {
		return e.Code
	}
	return ""
}

// failureMessage is the line for mcp_install's failure (mcp-errors.ts).
func failureMessage(cx *core.Scope, code, name string) string {
	switch code {
	case "mcp_client_missing":
		return locales.FailClientMissing(cx, name)
	case "mcp_config_invalid":
		return locales.FailConfigInvalid(cx, name)
	case "mcp_server_missing":
		return locales.FailServerMissing(cx)
	case "mcp_options_missing":
		return locales.FailOptionsMissing(cx)
	}
	return locales.FailWrite(cx, name)
}

// dialog is the waiting question, if any.
func (m *connect) dialog(cx *core.Scope) core.Node {
	return core.Show{When: func() bool { return m.confirm.Get() != nil }, Then: func(cx *core.Scope) core.Node {
		q := core.Untracked(cx, m.confirm.Get)
		if q == nil {
			return core.View{}
		}
		return ui.AlertDialog{Open: func() bool { return m.confirm.Get() != nil }, TestID: "mcp-confirm",
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					m.confirm.Set(nil)
				}
			},
			Title: q.title, Description: q.message,
			Actions: []ui.AlertAction{
				{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "mcp-confirm-cancel", OnPress: func() { m.confirm.Set(nil) }},
				{Text: q.confirm, Variant: ui.ButtonPrimary, TestID: "mcp-confirm-yes", OnPress: func() { m.confirm.Set(nil); q.yes() }},
			}}
	}}
}

// note is an always visible line of the group: what to do with the block below it, a result or a precondition.
func note(cx *core.Scope, text, id string) core.Node {
	colors := ui.ColorsOf(cx)
	t := ui.Text(text, 12.5, ui.Regular, colors.Muted)
	t.Style.LineHeight = 18
	t.TestID = id
	return core.View{Style: core.Style{Padding: core.Symmetric(4, 12)}, Children: []core.Node{t}}
}

func column(nodes ...core.Node) core.Node {
	return core.View{Style: core.Style{Gap: 2, Padding: core.Symmetric(4, 0)}, Children: nodes}
}
