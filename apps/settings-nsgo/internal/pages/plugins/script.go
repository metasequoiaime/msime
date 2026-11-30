package plugins

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/plugins/locales"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

func hookLabel(cx *core.Scope, hook string) string {
	switch hook {
	case "focus_in":
		return locales.HookFocusIn(cx)
	case "focus_out":
		return locales.HookFocusOut(cx)
	case "input":
		return locales.HookInput(cx)
	case "selection_retracted":
		return locales.HookRetracted(cx)
	case "candidate_selected":
		return locales.HookCandidateSelected(cx)
	case "before_commit":
		return locales.HookBeforeCommit(cx)
	case "commit":
		return locales.HookCommit(cx)
	case "composition_start":
		return locales.HookCompositionStart(cx)
	case "composition_update":
		return locales.HookCompositionUpdate(cx)
	case "composition_end":
		return locales.HookCompositionEnd(cx)
	case "candidates_shown":
		return locales.HookCandidatesShown(cx)
	case "candidates_hidden":
		return locales.HookCandidatesHidden(cx)
	case "candidates":
		return locales.HookCandidates(cx)
	case "command":
		return locales.HookCommand(cx)
	}
	return hook
}

func healthLabel(cx *core.Scope, disabled string) string {
	switch disabled {
	case "invalid":
		return locales.HealthInvalid(cx)
	case "init":
		return locales.HealthInit(cx)
	case "failed":
		return locales.HealthFailed(cx)
	case "slow":
		return locales.HealthSlow(cx)
	}
	return disabled
}

// commandStatus says where one of a plugin's / commands stands: what it takes to work while the plugin is not enabled or lacks 提供 / 指令, that the input method disabled it, else the host's resolution: live, or which command it lost to.
func (s *section) commandStatus(cx *core.Scope, p pluginkit.Package, trigger string, g *pluginkit.Grants) string {
	grant := g.Grant(p.ID)
	if pluginkit.GrantState(p, grant) != pluginkit.GrantEnabled {
		return locales.CommandNeedsGrant(cx)
	}
	if !slices.Contains(grant.Granted, pluginkit.CapProvideCommands) {
		return locales.CommandNotGranted(cx)
	}
	if pluginkit.HealthOf(g, p) != nil {
		return locales.CommandPluginDisabled(cx)
	}
	for _, c := range g.Commands {
		if c.ID != p.ID || c.Trigger != trigger {
			continue
		}
		switch c.Status {
		case "active":
			return locales.CommandActive(cx)
		case "shadowed_by_user_table":
			return locales.CommandShadowedByUser(cx, c.Conflict)
		case "shadowed_by_plugin":
			return locales.CommandShadowedByPlugin(cx, s.scriptName(c.ConflictID), c.Conflict)
		}
	}
	return locales.CommandInactive(cx)
}

// scriptName names a script plugin by its id.
func (s *section) scriptName(id string) string {
	for _, p := range s.scriptPacks() {
		if p.ID == id {
			return p.Name
		}
	}
	return id
}

// scriptState is a script plugin's settings and storage on its detail page, read again whenever the grants change (revoking persist_data deletes the storage).
type scriptState struct {
	s       *section
	cx      *core.Scope
	id      string
	state   *core.Signal[*pluginkit.ScriptState]
	loadErr *core.Signal[string]
	gen     int
}

func (st *scriptState) read() {
	st.gen++
	gen := st.gen
	var out pluginkit.ScriptState
	id := st.id
	rust.Do(st.cx, func(ctx context.Context) error {
		return st.s.call(ctx, map[string]any{"operation": "script_plugin_state", "id": id}, &out)
	}, func(err error) {
		if gen != st.gen {
			return
		}
		if err != nil {
			st.loadErr.Set(pluginkit.ErrorMessage(st.cx, err, locales.ScriptStateFailed(st.cx)))
			return
		}
		st.loadErr.Set("")
		st.state.Set(&out)
	})
}

// scriptView is one script plugin: when it runs, what it requests and holds, whether the input method disabled it, its place in the execution order, its settings, its bundled and stored data, enabling it through the grant dialog, adjusting the grant, clearing its data and deleting it.
func (s *section) scriptView(cx *core.Scope, p pluginkit.Package) core.Node {
	st := &scriptState{s: s, cx: cx, id: p.ID, state: core.NewSignalFunc[*pluginkit.ScriptState](cx, nil, never[*pluginkit.ScriptState]), loadErr: core.NewSignal(cx, "")}
	clearing := core.NewSignal(cx, false)
	clearErr := core.NewSignal(cx, "")
	// Read the state now and again whenever the grant file's revision moves.
	revision := core.NewMemo(cx, func() uint64 {
		if g := s.grants.Get(); g != nil {
			return g.Revision
		}
		return 0
	})
	cx.Effect(func() {
		revision.Get()
		core.Untracked(cx, func() bool { st.read(); return true })
	})
	storage := func() int64 {
		if v := st.state.Get(); v != nil {
			return v.StorageBytes
		}
		return 0
	}
	grant := func() *pluginkit.Grant { return s.grants.Get().Grant(p.ID) }
	state := func() string { return pluginkit.GrantState(p, grant()) }
	persisting := func() bool {
		g := grant()
		return (g != nil && slices.Contains(g.Granted, pluginkit.CapPersistData)) || storage() > 0
	}
	requested := pluginkit.SortCapabilities(p.Permissions)
	granted := func() []string {
		if state() != pluginkit.GrantEnabled {
			return nil
		}
		return pluginkit.SortCapabilities(grant().Granted)
	}
	openDialog := func() { s.openGrant(core.Untracked(cx, granted)) }
	revoke := func() {
		if !core.Untracked(cx, persisting) {
			s.revokeScript(p)
			return
		}
		s.asking.Set(&question{title: locales.RevokeTitle(cx), message: locales.RevokeMessage(cx, p.Name, pluginkit.DataDeletionNote(cx, core.Untracked(cx, storage))),
			confirm: locales.RevokeConfirm(cx), danger: true, yes: func() { s.revokeScript(p) }})
	}
	clear := func() {
		s.asking.Set(&question{title: locales.ClearTitle(cx), message: locales.ClearMessage(cx, p.Name, pluginkit.DataDeletionNote(cx, core.Untracked(cx, storage))),
			confirm: locales.Clear(cx), danger: true, yes: func() {
				clearing.Set(true)
				clearErr.Set("")
				st.gen++
				var out pluginkit.ScriptState
				rust.Do(cx, func(ctx context.Context) error {
					return s.call(ctx, map[string]any{"operation": "clear_script_data", "id": p.ID}, &out)
				}, func(err error) {
					clearing.Set(false)
					if err != nil {
						clearErr.Set(pluginkit.ErrorMessage(cx, err, locales.ClearFailed(cx)))
						return
					}
					st.state.Set(&out)
				})
			}})
	}
	nodes := []core.Node{header(cx, p.Name, s.backToList)}
	var extra []core.Node
	if p.Builtin {
		extra = append(extra, valueRow(cx, locales.InfoSource(cx), locales.ScriptBuiltin(cx), nil, "info-source"))
	}
	extra = append(extra, valueRow(cx, locales.Fingerprint(cx), pluginkit.ShortHash(p.ContentHash), []string{locales.FingerprintHelp(cx)}, "info-hash"))
	nodes = append(nodes, infoGroup(cx, p, locales.ScriptKind(cx), extra...))
	var hooks []core.Node
	for _, h := range p.Hooks {
		hooks = append(hooks, row.Row{Title: hookLabel(cx, h), TestID: "hook-" + h})
	}
	nodes = append(nodes, row.Group{Title: locales.HooksGroup(cx), Rows: hooks, TestID: "hooks"})
	nodes = append(nodes, core.Dynamic(func(cx *core.Scope) core.Node {
		g := granted()
		var rows []core.Node
		for _, c := range requested {
			v := locales.NotGranted(cx)
			if slices.Contains(g, c) {
				v = locales.Granted(cx)
			}
			rows = append(rows, valueRow(cx, pluginkit.CapabilityTitle(cx, c), v, []string{pluginkit.CapabilityDescription(cx, c, p)}, "perm-"+c))
		}
		var none func() string
		if len(requested) == 0 {
			none = func() string { return locales.NoPermissions(cx) }
		}
		return row.Group{Title: locales.PermissionsGroup(cx), Rows: rows, Note: none, TestID: "permissions"}
	}))
	if cmds := pluginkit.ScriptCommands(p); len(cmds) > 0 {
		nodes = append(nodes, core.Dynamic(func(cx *core.Scope) core.Node {
			g := s.grants.Get()
			var rows []core.Node
			for _, c := range cmds {
				rows = append(rows, valueRow(cx, "/"+c.Trigger, s.commandStatus(cx, p, c.Trigger, g), []string{c.Title}, "script-command-"+c.Trigger))
			}
			if !s.commandMode() {
				rows = append(rows, actionBlock(cx, locales.ScriptCommandModeNote(cx), "script-command-mode",
					button(locales.EnableCommandMode(cx), "enable-command-mode", nil, func() { s.enableLocalMode("command") })))
			}
			return row.Group{Title: locales.ScriptCommandsGroup(cx), Rows: rows, TestID: "script-commands"}
		}))
	}
	nodes = append(nodes, core.Dynamic(func(cx *core.Scope) core.Node {
		stateText := ""
		switch state() {
		case pluginkit.GrantUngranted:
			stateText = locales.StateUngranted(cx)
		case pluginkit.GrantStale:
			stateText = locales.StateStale(cx, pluginkit.StaleLabel(cx, p))
		case pluginkit.GrantEnabled:
			stateText = locales.StateEnabled(cx)
			if h := pluginkit.HealthOf(s.grants.Get(), p); h != nil {
				stateText += locales.StateHealth(cx, healthLabel(cx, h.Disabled))
			}
		case pluginkit.GrantDisabled:
			stateText = locales.StateDisabled(cx)
		}
		rows := []core.Node{
			switchrow.Row{Title: locales.Enable(cx), Help: []string{locales.ScriptEnableHelp(cx)}, TestID: "script-enable",
				Status:   func() string { return stateText },
				Checked:  func() bool { return state() == pluginkit.GrantEnabled },
				Disabled: s.working.Get,
				OnChange: func(on bool) {
					if on {
						openDialog()
					} else {
						revoke()
					}
				}},
		}
		if state() == pluginkit.GrantEnabled && len(requested) > 0 {
			rows = append(rows, actionBlock(cx, "", "adjust", button(locales.AdjustGrant(cx), "adjust-grant", s.working.Get, openDialog)))
		}
		return row.Group{Title: locales.StateGroup(cx), Rows: rows, TestID: "script-state"}
	}))
	// With one running script both buttons would be off and there is no order to speak of, so the order shows from two on, or while this one is past the eighth and does not run.
	nodes = append(nodes, core.Dynamic(func(cx *core.Scope) core.Node {
		running := s.running()
		pos := slices.Index(running, p.ID)
		if state() != pluginkit.GrantEnabled || (len(running) < 2 && pos >= 0) {
			return core.View{}
		}
		text := locales.OrderPosition(cx, strconv.Itoa(pos+1), strconv.Itoa(len(running)))
		if pos < 0 {
			text = locales.OrderOverLimit(cx)
		}
		return row.Group{Title: locales.OrderGroup(cx), Help: []string{locales.OrderHelp(cx)}, TestID: "script-order", Rows: []core.Node{
			actionBlock(cx, text, "order",
				button(locales.MoveEarlier(cx), "move-earlier", func() bool { return s.working.Get() || pos <= 0 }, func() { s.moveScript(p.ID, -1) }),
				button(locales.MoveLater(cx), "move-later", func() bool { return s.working.Get() || pos < 0 || pos >= len(running)-1 }, func() { s.moveScript(p.ID, 1) })),
		}}
	}))
	if len(p.Settings) > 0 {
		// The form is laid out once the first state arrived and keeps its draft afterwards; later reads only move what it compares the draft with.
		loaded := core.NewMemo(cx, func() bool { return st.state.Get() != nil })
		nodes = append(nodes, core.Dynamic(func(cx *core.Scope) core.Node {
			if !loaded.Get() {
				if msg := st.loadErr.Get(); msg != "" {
					return row.Group{Title: locales.SettingsGroup(cx), TestID: "script-settings", Note: func() string { return msg }}
				}
				return core.View{}
			}
			return s.settingsForm(cx, p, st)
		}))
	}
	nodes = append(nodes, core.Dynamic(func(cx *core.Scope) core.Node {
		if p.DataBytes <= 0 && !persisting() {
			return core.View{}
		}
		var rows []core.Node
		if p.DataBytes > 0 {
			rows = append(rows, valueRow(cx, locales.BundledData(cx), pluginkit.Kilobytes(p.DataBytes), []string{locales.BundledDataHelp(cx)}, "bundled-data"))
		}
		if persisting() {
			rows = append(rows, valueRow(cx, locales.StoredData(cx), pluginkit.Kilobytes(storage()), []string{locales.StoredDataHelp(cx)}, "stored-data"),
				core.View{Style: core.Style{Gap: 6, Padding: core.Symmetric(6, 12)}, Children: []core.Node{
					noteFunc(cx, clearErr.Get, "clear-error", true),
					button(locales.ClearData(cx), "clear-data", func() bool { return s.working.Get() || clearing.Get() || storage() == 0 }, clear),
				}})
		}
		return row.Group{Title: locales.DataGroup(cx), Rows: rows, TestID: "script-data"}
	}))
	risk := pluginkit.ResidualRisk(cx, s.f.platform)
	var riskNote func() string
	if risk != "" {
		riskNote = func() string { return risk }
	}
	nodes = append(nodes, row.Group{Title: locales.SafetyGroup(cx), Help: []string{locales.SafetyHelp(cx)}, Note: riskNote, TestID: "safety"})
	if !p.Builtin {
		nodes = append(nodes, s.removeGroup(cx, p, locales.RemoveScriptHelp(cx)))
	}
	nodes = append(nodes, core.Dynamic(func(cx *core.Scope) core.Node {
		if !s.grant.open.Get() {
			return core.View{}
		}
		g := core.Untracked(cx, grant)
		var status func(string) string
		if core.Untracked(cx, state) == pluginkit.GrantEnabled {
			grants := core.Untracked(cx, s.grants.Get)
			status = func(trigger string) string { return s.commandStatus(cx, p, trigger, grants) }
		}
		return s.grantDialog(cx, grantDialog{pack: p, saved: g, storageBytes: core.Untracked(cx, storage),
			stale: core.Untracked(cx, state) == pluginkit.GrantStale, commandStatus: status})
	}))
	return core.View{TestID: "script-detail", Style: core.Style{Gap: 16}, Children: nodes}
}

// grantDialog is what the grant dialog shows of the pack now.
type grantDialog struct {
	pack          pluginkit.Package
	saved         *pluginkit.Grant
	storageBytes  int64
	stale         bool
	commandStatus func(trigger string) string
}

// grantState is the open grant dialog's edit, kept by the section so it outlives the detail being laid out again: a pack replaced while the dialog is open (plugin_script_changed) is read again and the dialog stays, over the new content.
type grantState struct {
	open, busy, deletionShown *core.Signal[bool]
	chosen                    *core.Signal[[]string]
	failure                   *core.Signal[string]
}

func newGrantState(cx *core.Scope) grantState {
	return grantState{open: core.NewSignal(cx, false), busy: core.NewSignal(cx, false), deletionShown: core.NewSignal(cx, false),
		chosen: core.NewSignalFunc(cx, []string(nil), slices.Equal[[]string]), failure: core.NewSignal(cx, "")}
}

// openGrant opens the grant dialog checking initial: the grant now when adjusting it and nothing for a new grant (a stale one included), so 长期保存数据 is never checked in advance.
func (s *section) openGrant(initial []string) {
	s.grant.chosen.Set(pluginkit.SortCapabilities(initial))
	s.grant.busy.Set(false)
	s.grant.failure.Set("")
	s.grant.deletionShown.Set(false)
	s.grant.open.Set(true)
}

func (s *section) closeGrant() { s.grant.open.Set(false) }

// grantDialog asks which requested capabilities to grant, grouped into reading text, changing it and keeping data, with dependencies following and exclusive pairs never both checked; confirming enables the plugin. A grant that deletes the plugin's stored data says so and asks once more.
func (s *section) grantDialog(cx *core.Scope, d grantDialog) core.Node {
	colors := ui.ColorsOf(cx)
	requested := pluginkit.SortCapabilities(d.pack.Permissions)
	chosen, busy, failure, deletionShown := s.grant.chosen, s.grant.busy, s.grant.failure, s.grant.deletionShown
	// selected are the requested capabilities checked: a pack replaced while the dialog was open may no longer request one still in chosen, which neither shows nor counts.
	selected := func() []string {
		var out []string
		for _, c := range chosen.Get() {
			if slices.Contains(requested, c) {
				out = append(out, c)
			}
		}
		return out
	}
	deletes := func() bool { return pluginkit.GrantDeletesData(d.saved, selected(), d.storageBytes) }
	confirming := func() bool { return deletes() && deletionShown.Get() }
	confirm := func() {
		if core.Untracked(cx, deletes) && !deletionShown.GetUntracked() {
			deletionShown.Set(true)
			return
		}
		busy.Set(true)
		failure.Set("")
		s.grantScript(d.pack, core.Untracked(cx, selected), func(err error) {
			if err != nil {
				failure.Set(pluginkit.ErrorMessage(cx, err, locales.GrantFailed(cx)))
				busy.Set(false)
				return
			}
			busy.Set(false)
			s.closeGrant()
		})
	}
	cancel := func() {
		if !busy.GetUntracked() {
			s.closeGrant()
		}
	}
	text := func(t string, c func() core.Color, id string) core.Text {
		n := ui.Text(t, 12.5, ui.Regular, c)
		n.Style.LineHeight = 18
		n.TestID = id
		return n
	}
	var body []core.Node
	if d.stale {
		body = append(body, text(locales.GrantStale(cx, pluginkit.StaleLabel(cx, d.pack)), colors.Danger, "grant-stale"))
	}
	body = append(body, text(locales.GrantIntro(cx), colors.Muted, "grant-intro"))
	if cmds := pluginkit.ScriptCommands(d.pack); len(cmds) > 0 {
		var lines []core.Node
		for _, c := range cmds {
			l := "/" + c.Trigger + " " + c.Title
			if d.commandStatus != nil {
				l = locales.CommandWithStatus(cx, l, d.commandStatus(c.Trigger))
			}
			lines = append(lines, text(l, colors.Muted, "grant-command-"+c.Trigger))
		}
		body = append(body, core.View{Role: core.RoleGroup, Label: locales.GrantCommandsLabel(cx), Style: core.Style{Gap: 2}, Children: append([]core.Node{text(locales.GrantCommands(cx), colors.Muted, "grant-commands")}, lines...)})
	}
	if len(requested) > 0 {
		var groups []core.Node
		for _, g := range pluginkit.CapabilityGroups {
			var caps []string
			for _, c := range g.Capabilities {
				if slices.Contains(requested, c) {
					caps = append(caps, c)
				}
			}
			if len(caps) == 0 {
				continue
			}
			var items []core.Node
			for _, c := range caps {
				capability := c
				items = append(items, core.Dynamic(func(cx *core.Scope) core.Node {
					sel := selected()
					blockedBy := ""
					for _, partner := range pluginkit.ExclusivePartners(capability) {
						if slices.Contains(sel, partner) {
							blockedBy = partner
							break
						}
					}
					descColor := colors.Muted
					if capability == pluginkit.CapPersistData {
						descColor = colors.Danger
					}
					children := []core.Node{
						ui.Text(pluginkit.CapabilityTitle(cx, capability), 13, ui.Medium, colors.Text),
						text(pluginkit.CapabilityDescription(cx, capability, d.pack), descColor, "cap-text-"+capability),
					}
					var notes []string
					if req := pluginkit.Requires[capability]; req != "" {
						notes = append(notes, locales.Requires(cx, pluginkit.CapabilityTitle(cx, req)))
					}
					if blockedBy != "" {
						notes = append(notes, locales.ExcludedBy(cx, pluginkit.CapabilityTitle(cx, blockedBy)))
					}
					if len(notes) > 0 {
						children = append(children, text(strings.Join(notes, ""), colors.Muted, "cap-note-"+capability))
					}
					return ui.Checkbox{Label: pluginkit.CapabilityTitle(cx, capability), TestID: "cap-" + capability,
						Checked:  func() bool { return slices.Contains(selected(), capability) },
						Disabled: func() bool { return busy.Get() || blockedBy != "" },
						OnChange: func(on bool) {
							deletionShown.Set(false)
							chosen.Set(pluginkit.ToggleCapability(chosen.GetUntracked(), capability, on, requested))
						},
						Children: []core.Node{core.View{Style: core.Style{Gap: 2, FlexShrink: 1}, Children: children}}}
				}))
			}
			groups = append(groups, core.View{Role: core.RoleGroup, Label: g.Title(cx), Style: core.Style{Gap: 6}, Children: append([]core.Node{
				ui.Text(g.Title(cx), 12, ui.Medium, colors.Muted)}, items...)})
		}
		body = append(body, core.View{Role: core.RoleGroup, Label: locales.AllowLabel(cx), Style: core.Style{Gap: 10}, Children: groups})
		if len(d.pack.Settings) > 0 {
			body = append(body, text(locales.GrantSettingsNote(cx), colors.Muted, "grant-settings"))
		}
	} else {
		parts := []string{locales.KnowsEvents(cx)}
		if d.pack.DataBytes > 0 {
			parts = append(parts, locales.ReadsOwnData(cx))
		}
		if len(d.pack.Settings) > 0 {
			parts = append(parts, locales.ReadsSettings(cx))
		}
		body = append(body, text(locales.NothingRequested(cx, strings.Join(parts, "、")), colors.Muted, "grant-nothing"))
	}
	if risk := pluginkit.ResidualRisk(cx, s.f.platform); risk != "" {
		body = append(body, text(risk, colors.Danger, "grant-risk"))
	}
	body = append(body, core.Show{When: confirming, Then: func(cx *core.Scope) core.Node {
		t := text(locales.GrantDeletes(cx, pluginkit.CapabilityTitle(cx, pluginkit.CapPersistData), pluginkit.DataDeletionNote(cx, d.storageBytes)), colors.Danger, "grant-deletes")
		t.Role = core.RoleAlert
		return t
	}}, noteFunc(cx, failure.Get, "grant-error", true))
	okLabel := func() string {
		if confirming() {
			return locales.DeleteAndGrant(cx)
		}
		return locales.GrantAndEnable(cx)
	}
	return ui.Dialog{Open: func() bool { return true }, Title: locales.GrantTitle(cx, d.pack.Name), TestID: "grant-dialog", Role: core.RoleAlertDialog,
		NoCloseOnBackdropPress: true,
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				cancel()
			}
		},
		Children: []core.Node{core.View{Style: core.Style{Gap: 10}, Children: body}},
		// Cancel comes first and takes the focus: the dialog opens from a switch, and a held Space or Return must not grant reading and writing text.
		Footer: []core.Node{
			ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "grant-cancel", Disabled: busy.Get, OnPress: cancel},
			core.Dynamic(func(cx *core.Scope) core.Node {
				return ui.Button{Text: okLabel(), Variant: ui.ButtonPrimary, TestID: "grant-confirm", Disabled: busy.Get, OnPress: confirm}
			}),
		}}
}

var integer = regexp.MustCompile(`^-?\d+$`)

// settingsForm is the form [[script.settings]] declares: switches, selects, integers and text, saved together. A value the host refuses is said under its setting.
func (s *section) settingsForm(cx *core.Scope, p pluginkit.Package, st *scriptState) core.Node {
	current := func() map[string]any {
		if v := st.state.Get(); v != nil {
			return v.Values
		}
		return nil
	}
	values := core.Untracked(cx, current)
	draft := map[string]*core.Signal[string]{}
	bools := map[string]*core.Signal[bool]{}
	for _, set := range p.Settings {
		v := pluginkit.SettingValue(set, values)
		switch set.Type {
		case "bool":
			b, _ := v.(bool)
			bools[set.Key] = core.NewSignal(cx, b)
		case "number":
			n, _ := v.(int64)
			draft[set.Key] = core.NewSignal(cx, strconv.FormatInt(n, 10))
		default:
			str, _ := v.(string)
			draft[set.Key] = core.NewSignal(cx, str)
		}
	}
	busy := core.NewSignal(cx, false)
	saved := core.NewSignal(cx, false)
	failKey := core.NewSignal(cx, "")
	failMsg := core.NewSignal(cx, "")
	parsed := func(set pluginkit.Setting) (any, bool) {
		switch set.Type {
		case "bool":
			return bools[set.Key].Get(), true
		case "number":
			raw := strings.TrimSpace(draft[set.Key].Get())
			if !integer.MatchString(raw) {
				return nil, false
			}
			n, err := strconv.ParseInt(raw, 10, 64)
			return n, err == nil
		}
		return draft[set.Key].Get(), true
	}
	issue := func(set pluginkit.Setting) string {
		v, ok := parsed(set)
		switch set.Type {
		case "number":
			n, _ := v.(int64)
			if !ok || n < set.Min || n > set.Max {
				return locales.SettingRange(cx, strconv.FormatInt(set.Min, 10), strconv.FormatInt(set.Max, 10))
			}
		case "text":
			if str, _ := v.(string); set.MaxLength > 0 && pluginkit.UTF16Len(str) > set.MaxLength {
				return locales.SettingLength(cx, strconv.Itoa(set.MaxLength))
			}
		}
		return ""
	}
	dirty := func() bool {
		for _, set := range p.Settings {
			v, ok := parsed(set)
			if !ok || v != pluginkit.SettingValue(set, current()) {
				return true
			}
		}
		return false
	}
	blocked := func() bool {
		for _, set := range p.Settings {
			if issue(set) != "" {
				return true
			}
		}
		return false
	}
	changed := func() { failKey.Set(""); failMsg.Set(""); saved.Set(false) }
	save := func() {
		next := map[string]any{}
		for _, set := range p.Settings {
			next[set.Key] = core.Untracked(cx, func() any { x, _ := parsed(set); return x })
		}
		busy.Set(true)
		changed()
		st.gen++
		var out pluginkit.ScriptState
		rust.Do(cx, func(ctx context.Context) error {
			return s.call(ctx, map[string]any{"operation": "set_script_settings", "id": p.ID, "values": next}, &out)
		}, func(err error) {
			busy.Set(false)
			if err != nil {
				if pluginkit.Code(err) == "plugin_script_setting_invalid" {
					failKey.Set(pluginkit.SettingErrorKey(pluginkit.Detail(err)))
				}
				failMsg.Set(pluginkit.ErrorMessage(cx, err, locales.SettingsSaveFailed(cx)))
				return
			}
			saved.Set(true)
			st.state.Set(&out)
		})
	}
	locked := func() bool { return s.working.Get() || busy.Get() }
	var rows []core.Node
	for _, set := range p.Settings {
		set := set
		var help []string
		if set.Description != "" {
			help = []string{set.Description}
		}
		problem := func() string {
			if i := issue(set); i != "" {
				return i
			}
			if failKey.Get() == set.Key {
				return failMsg.Get()
			}
			return ""
		}
		id := "setting-" + set.Key
		switch set.Type {
		case "bool":
			rows = append(rows, row.Row{Title: set.Title, Help: help, Problem: problem, TestID: id, Disabled: locked,
				Control: ui.Switch{Label: set.Title, TestID: id + "-switch", Checked: bools[set.Key].Get, OnChange: func(on bool) { bools[set.Key].Set(on); changed() }}})
		case "choice":
			var opts []ui.Option[string]
			for _, o := range set.Options {
				opts = append(opts, ui.Option[string]{Value: o.Value, Label: o.Title})
			}
			rows = append(rows, selectrow.Row[string]{Title: set.Title, Help: help, Status: problem, Options: opts, TestID: id, Disabled: locked,
				Value: draft[set.Key].Get, OnChange: func(v string) { draft[set.Key].Set(v); changed() }})
		default:
			in := ui.Input{Label: set.Title, TestID: id + "-input", Value: draft[set.Key].Get, Disabled: locked, Style: core.Style{Width: core.Pt(200)},
				OnChange: func(v string) { draft[set.Key].Set(v); changed() }}
			if set.Type == "number" {
				in.KeyboardType = core.KeyboardNumber
			} else if set.MaxLength > 0 {
				in.MaxLength = set.MaxLength
			}
			rows = append(rows, row.Row{Title: set.Title, Help: help, Problem: problem, TestID: id, Control: in})
		}
	}
	rows = append(rows, core.View{Style: core.Style{Gap: 6, Padding: core.Symmetric(6, 12)}, Children: []core.Node{
		noteFunc(cx, func() string {
			if failKey.Get() == "" {
				return failMsg.Get()
			}
			return ""
		}, "settings-error", true),
		noteFunc(cx, func() string {
			if saved.Get() && !dirty() {
				return locales.SettingsSaved(cx)
			}
			return ""
		}, "settings-saved", false),
		ui.Button{Text: locales.SaveSettings(cx), Variant: ui.ButtonSecondary, TestID: "settings-save", OnPress: save,
			Disabled: func() bool { return locked() || !dirty() || blocked() }},
	}})
	return row.Group{Title: locales.SettingsGroup(cx), Help: []string{locales.ScriptSettingsHelp(cx)}, Rows: rows, TestID: "script-settings"}
}
