package ai

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/ai/locales"
	"msime/settings-nsgo/internal/pages/ai/providers"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
	"msime/settings-nsgo/internal/widgets/textrow"
)

// The core methods the page reads: the provider catalog and the switch patch of client-providers' provider_catalog, and the endpoint's origin, problem and hint (ai::endpoint).
const (
	MethodCatalog       = "ai_provider_catalog"
	MethodProviderPatch = "ai_provider_update"
	MethodEndpointCheck = "ai_endpoint_check"
)

// ChatRoute is the AI 对话 sub-page.
const ChatRoute = "settings:chat"

// EndpointCheck is ai_endpoint_check's value: the key ai_assistant.tokens stores the token under (null when the endpoint is not usable), the problem and the line the page shows under the field.
type EndpointCheck struct {
	Origin  *string `json:"origin"`
	Problem *string `json:"problem"`
	Hint    string  `json:"hint"`
	// endpoint is the endpoint checked.
	endpoint string
}

// assist is the 输入辅助 content's state.
type assist struct {
	cx       *core.Scope
	st       *prefs.Store
	client   *rust.Client
	shell    platform.Shell
	caps     caps.Caps
	platform string
	mobile   bool
	options  string

	catalog *core.Signal[Catalog]
	check   *core.Resource[EndpointCheck]
	linux   *providers.Linux
	// draft is the token typed for the Linux credential file, kept until it is saved.
	draft *core.Signal[string]
	// models are the ones fetched for modelsKey.
	models    *core.Signal[[]string]
	modelsKey *core.Signal[string]
	status    *core.Signal[string]
	fetching  *core.Signal[bool]
	fetches   int
	// tokenVersion counts the token changes, which make a fetched list stale.
	tokenVersion *core.Signal[int]
}

// Assistance is the 输入辅助 content: the 服务 group, 联想 where the host lets the user choose the candidate count, 网络 on desktop, the phones' polish test, the English online candidates switch where the host offers it, and the entry to AI 对话.
func Assistance(cx *core.Scope) core.Node {
	st := prefs.Use(cx)
	if st == nil {
		return core.View{}
	}
	c := caps.Use(cx)
	env := hostenv.Use(cx)
	a := &assist{cx: cx, st: st, client: rust.Use(cx), shell: platform.Use(cx), caps: c, platform: c.Platform, mobile: c.Mobile, options: env.HostOptions,
		catalog: core.NewSignalFunc[Catalog](cx, nil, nil), draft: core.NewSignal(cx, ""),
		models: core.NewSignalFunc[[]string](cx, nil, nil), modelsKey: core.NewSignal(cx, ""), status: core.NewSignal(cx, ""),
		fetching: core.NewSignal(cx, false), tokenVersion: core.NewSignal(cx, 0)}
	if a.platform == "" {
		a.platform, a.mobile = env.Platform, env.Mobile
	}
	a.linux = providers.NewLinux(cx)
	a.loadCatalog()
	a.check = core.NewResource(cx, func() (string, bool) {
		e := a.ai().Endpoint
		return e, e != "" && a.client != nil
	}, func(ctx context.Context, endpoint string, _ core.ResourceInfo) (EndpointCheck, error) {
		var out EndpointCheck
		err := a.client.Call(ctx, MethodEndpointCheck, endpoint, &out)
		out.endpoint = endpoint
		return out, err
	})
	groups := []core.Node{a.serviceGroup(cx)}
	if a.candidateLimitShown() {
		groups = append(groups, a.suggestGroup(cx))
	}
	if a.desktop() {
		groups = append(groups, a.networkGroup(cx))
	}
	if !a.desktop() && a.client != nil && a.client.Has(providers.MethodPolish) {
		groups = append(groups, a.toolsGroup(cx))
	}
	if c.Bool("english_online_candidates", false) {
		groups = append(groups, row.Group{Title: locales.EnglishGroup(cx), TestID: "english-group", Rows: []core.Node{
			switchrow.Row{Title: locales.EnglishOnline(cx), Help: []string{locales.EnglishOnlineHelp(cx)}, TestID: "english-online",
				Checked: prefs.Bool(st, "english_online_candidates", false), OnChange: func(v bool) { st.Set("english_online_candidates", v) },
				Disabled: a.busy},
		}})
	}
	if _, ok := shell.Lookup("chat"); ok && c.Page("chat") {
		groups = append(groups, row.Group{Title: locales.ChatGroup(cx), TestID: "chat-group", Rows: []core.Node{
			row.Row{Title: locales.ChatEntry(cx), Help: []string{locales.ChatEntryHelp(cx)}, TestID: "chat-entry",
				Control: ui.Button{Text: locales.OpenPage(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "chat-entry-open",
					OnPress: func() { shell.Navigate(cx, ChatRoute) }}},
		}})
	}
	return core.View{TestID: "ai-settings", Style: core.Style{Gap: 20}, Children: groups}
}

func (a *assist) desktop() bool {
	return a.platform == hostenv.PlatformMacOS || a.platform == hostenv.PlatformWindows || a.platform == hostenv.PlatformLinux
}

func (a *assist) linuxHost() bool { return a.platform == hostenv.PlatformLinux }

// busy greys the controls until the document is loaded and while a conflict waits for an answer.
func (a *assist) busy() bool { return a.st.State() != prefs.Ready }

// ai is the ai_assistant preferences, tracked.
func (a *assist) ai() Assistant {
	m, _ := a.st.Get("ai_assistant").(map[string]any)
	return AssistantOf(m)
}

func (a *assist) peek() Assistant { return core.Untracked(a.cx, a.ai) }

// setAI writes members of ai_assistant together.
func (a *assist) setAI(patch map[string]any) {
	values := make(map[string]any, len(patch))
	for k, v := range patch {
		values["ai_assistant."+k] = v
	}
	a.st.SetMany(values)
}

// loadCatalog reads the provider catalog once.
func (a *assist) loadCatalog() {
	if a.client == nil || !a.client.Has(MethodCatalog) {
		return
	}
	var catalog Catalog
	rust.Do(a.cx, func(ctx context.Context) error {
		return a.client.Call(ctx, MethodCatalog, nil, &catalog)
	}, func(err error) {
		if err == nil {
			a.catalog.Set(catalog)
		}
	})
}

// endpoint is the check of the current endpoint, tracked; ok is false while it is unchecked, being checked or empty.
func (a *assist) endpoint() (EndpointCheck, bool) {
	ai := a.ai()
	if ai.Endpoint == "" {
		return EndpointCheck{}, false
	}
	v, ok := a.check.Get()
	if !ok || v.endpoint != ai.Endpoint {
		return EndpointCheck{}, false
	}
	return v, true
}

// origin is the endpoint's token origin, "" while the endpoint is not usable.
func (a *assist) origin() string {
	if v, ok := a.endpoint(); ok && v.Origin != nil {
		return *v.Origin
	}
	return ""
}

// hint is the line under an unusable endpoint, "" for a usable one.
func (a *assist) hint() string {
	v, _ := a.endpoint()
	return v.Hint
}

func (a *assist) usesToken() bool { return a.catalog.Get().UsesToken(a.ai().Provider) }

// token is the token stored for the endpoint's origin, tracked; never shown, only sent with the shell's own requests.
func (a *assist) token() string { return a.ai().TokenFor(a.origin(), a.usesToken()) }

// linuxCredentials reports whether this host keeps the AI credential in the Linux provider file the page can write.
func (a *assist) linuxCredentials() bool { return a.linux != nil }

func (a *assist) serviceGroup(cx *core.Scope) core.Node {
	help := locales.EnableHelpDesktop(cx)
	switch a.platform {
	case hostenv.PlatformIOS:
		help = locales.EnableHelpIos(cx)
	case hostenv.PlatformAndroid:
		help = locales.EnableHelpAndroid(cx)
	}
	rows := []core.Node{
		switchrow.Row{Title: locales.Enable(cx), Help: []string{help}, TestID: "ai-enabled",
			Checked: func() bool { return a.ai().Enabled }, OnChange: func(v bool) { a.setAI(map[string]any{"enabled": v}) }, Disabled: a.busy},
		a.providerRow(cx),
		textrow.Row{Title: locales.Endpoint(cx), Placeholder: locales.EndpointPlaceholder(cx), TestID: "ai-endpoint",
			Value: func() string { return a.ai().Endpoint }, Disabled: a.busy,
			OnCommit: func(v string) {
				a.setAI(SlotUpdate(core.Untracked(cx, a.catalog.Get), a.peek(), "endpoint", v))
			}},
		core.Show{When: func() bool { return a.ai().Endpoint == "" || a.hint() != "" }, Then: func(cx *core.Scope) core.Node {
			return statusLine(cx, func() string {
				if a.ai().Endpoint == "" {
					return locales.EndpointRequired(cx)
				}
				return a.hint()
			}, "ai-endpoint-hint")
		}},
		a.credentialRows(cx),
		a.documentationRow(cx),
	}
	rows = append(rows, a.modelRows(cx)...)
	rows = append(rows,
		core.Show{When: func() bool { return a.ai().Provider == "deepseek" }, Then: func(cx *core.Scope) core.Node {
			return selectrow.Row[string]{Title: locales.Thinking(cx), Help: []string{locales.ThinkingHelp(cx)}, TestID: "ai-thinking",
				Options: []ui.Option[string]{{Value: "disabled", Label: locales.ThinkingDisabled(cx)}, {Value: "low", Label: locales.ThinkingLow(cx)},
					{Value: "high", Label: locales.ThinkingHigh(cx)}, {Value: "max", Label: locales.ThinkingMax(cx)}},
				Value: func() string { return a.ai().Thinking }, OnChange: func(v string) { a.setAI(map[string]any{"thinking": v}) }, Disabled: a.busy}
		}},
	)
	if a.client != nil && a.client.Has(providers.MethodModels) {
		rows = append(rows, a.catalogRow(cx))
	}
	rows = append(rows, a.promptRows(cx))
	if test := a.testRow(cx); test != nil {
		rows = append(rows, test)
	}
	return row.Group{Title: locales.ServiceGroup(cx), TestID: "service-group", Rows: rows}
}

// providerRow switches the provider through ai_provider_update, which writes the current endpoint and model back to the old provider's slots and fills them from the new one's (or its defaults).
func (a *assist) providerRow(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		catalog := a.catalog.Get()
		selected := core.Untracked(cx, func() string { return a.ai().Provider })
		var opts []ui.Option[string]
		listed := false
		for _, p := range catalog.Offered(a.desktop(), selected) {
			opts = append(opts, ui.Option[string]{Value: p.ID, Label: p.Title, TestID: "provider-" + p.ID})
			listed = listed || p.ID == selected
		}
		if !listed && selected != "" {
			opts = append(opts, ui.Option[string]{Value: selected, Label: selected})
		}
		return selectrow.Row[string]{Title: locales.Provider(cx), TestID: "ai-provider", Options: opts,
			Value: func() string { return a.ai().Provider }, Disabled: func() bool { return a.busy() || len(catalog) == 0 },
			OnChange: a.switchProvider}
	})
}

func (a *assist) switchProvider(provider string) {
	current := a.peek()
	if provider == current.Provider || a.client == nil {
		return
	}
	request := map[string]any{"provider": provider, "current": current.ProviderFields()}
	var patch map[string]any
	rust.Do(a.cx, func(ctx context.Context) error {
		return a.client.Call(ctx, MethodProviderPatch, request, &patch)
	}, func(err error) {
		if err == nil && patch != nil {
			a.setAI(patch)
		}
	})
}

// credentialRows are the token: none for a service that does not authenticate; on Linux the provider file's credential (or where to configure it); elsewhere the token stored under the endpoint's origin in the preferences. They are rebuilt only when the provider's need of a token changes.
func (a *assist) credentialRows(cx *core.Scope) core.Node {
	usesToken := core.NewMemo(cx, a.usesToken)
	return core.Show{When: usesToken.Get, Then: a.tokenRows}
}

func (a *assist) tokenRows(cx *core.Scope) core.Node {
	if a.linuxHost() {
		if !a.linuxCredentials() {
			return row.Row{Title: locales.Token(cx), Help: []string{locales.LinuxProviderHelp(cx)}, TestID: "ai-token-linux",
				Status: func() string { return locales.LinuxProviderStatus(cx) }}
		}
		return a.linuxCredential(cx)
	}
	return providers.Secret{Title: locales.Token(cx), Label: "AI API Token", TestID: "ai-token",
		Stored: func() bool { return a.token() != "" },
		Status: func() string {
			if origin := a.origin(); origin != "" {
				address := ServiceAddress(a.ai().Endpoint)
				if address == "" {
					address = origin
				}
				return locales.TokenServiceAddress(cx, address)
			}
			if h := a.hint(); h != "" {
				return h
			}
			return locales.TokenNeedsEndpoint(cx)
		},
		Disabled: func() bool { return a.busy() || a.origin() == "" },
		OnCommit: func(v string) { a.setToken(v) },
		OnClear:  func() { a.setToken("") },
	}
}

// setToken stores the token under the endpoint's origin and drops the legacy single token, as updateToken does.
func (a *assist) setToken(value string) {
	origin := core.Untracked(a.cx, a.origin)
	if origin == "" {
		return
	}
	current := a.peek()
	tokens := make(map[string]string, len(current.Tokens)+1)
	for k, v := range current.Tokens {
		tokens[k] = v
	}
	if value == "" {
		delete(tokens, origin)
	} else {
		tokens[origin] = value
	}
	a.tokenVersion.Set(a.tokenVersion.GetUntracked() + 1)
	a.setAI(map[string]any{"token": "", "tokens": anyMap(tokens)})
}

// linuxCredential is the Linux AI credential: bound to the endpoint and model above, saved into ai-provider.json (aiCredentialEditorModel).
func (a *assist) linuxCredential(cx *core.Scope) core.Node {
	stored := func() (providers.AICredential, bool) { return a.linux.AI(a.ai().Provider) }
	status := func() string {
		if s := a.linux.Status(); s != nil && s.AIInvalid {
			return locales.LinuxTokenInvalid(cx)
		}
		c, ok := stored()
		ai := a.ai()
		switch {
		case !ok:
			return locales.LinuxTokenUnsaved(cx)
		case c.Endpoint == ai.Endpoint && c.Model == ai.Model:
			return locales.LinuxTokenMatches(cx)
		}
		return locales.LinuxTokenMismatch(cx, c.Endpoint, c.Model)
	}
	save := func() {
		ai := a.peek()
		token := a.draft.GetUntracked()
		params := map[string]any{"provider": ai.Provider, "endpoint": ai.Endpoint, "model": ai.Model}
		if strings.TrimSpace(token) != "" {
			params["token"] = token
		}
		a.linux.Run(providers.KindAI, providers.MethodLinuxSaveAI, params, providers.SavedMessage(cx), func() {
			if a.draft.GetUntracked() == token {
				a.draft.Set("")
			}
			a.tokenVersion.Set(a.tokenVersion.GetUntracked() + 1)
		})
	}
	clear := func() {
		a.linux.Run(providers.KindAI, providers.MethodLinuxClearAI, map[string]any{"provider": a.peek().Provider}, providers.ClearedMessage(cx), func() {
			a.tokenVersion.Set(a.tokenVersion.GetUntracked() + 1)
		})
	}
	return core.View{Children: []core.Node{
		providers.Secret{Title: locales.Token(cx), Label: "AI API Token", Help: []string{locales.LinuxTokenHelp(cx)}, TestID: "ai-token",
			Status: status, Draft: a.draft.Get, OnDraftChange: a.draft.Set,
			Disabled: func() bool { return a.origin() == "" }},
		providers.Actions{Linux: a.linux, Kind: providers.KindAI, TestID: "ai-credential",
			Stored: func() bool { _, ok := stored(); return ok },
			SaveDisabled: func() bool {
				_, ok := stored()
				return a.origin() == "" || strings.TrimSpace(a.ai().Model) == "" || (strings.TrimSpace(a.draft.Get()) == "" && !ok)
			},
			OnSave: save, OnClear: clear},
	}}
}

// documentationRow opens the provider's API key documentation where the platform can open a URL.
func (a *assist) documentationRow(cx *core.Scope) core.Node {
	if a.shell == nil || !a.shell.Can(platform.CanOpenURL) {
		return core.View{}
	}
	type link struct{ title, url string }
	current := core.NewMemo(cx, func() link {
		p, _ := a.catalog.Get().Lookup(a.ai().Provider)
		return link{p.Title, p.Documentation}
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		l := current.Get()
		if l.url == "" {
			return core.View{}
		}
		return a.documentation(cx, l.title, l.url)
	})
}

func (a *assist) documentation(cx *core.Scope, title, url string) core.Node {
	failed := core.NewSignal(cx, "")
	return row.Row{Title: locales.Documentation(cx), Problem: failed.Get, TestID: "ai-documentation",
		Control: ui.Button{Text: locales.DocumentationOpen(cx), Label: locales.DocumentationLabel(cx, title), Variant: ui.ButtonGhost, Size: ui.SizeSmall,
			TestID: "ai-documentation-open", OnPress: func() {
				failed.Set("")
				shell := a.shell
				rust.Do(cx, func(ctx context.Context) error { return shell.OpenURL(ctx, url) }, func(err error) {
					if err != nil {
						failed.Set(locales.DocumentationFailed(cx, err.Error()))
					}
				})
			}}}
}

// modelKey is what a fetched list belongs to: the provider, endpoint and token it was fetched with.
func (a *assist) modelKey() string {
	ai := a.ai()
	return ai.Provider + "\n" + ai.Endpoint + "\n" + strconv.Itoa(a.tokenVersion.Get())
}

// fetched is the model list fetched for the current configuration, tracked.
func (a *assist) fetched() []string {
	if a.modelsKey.Get() != a.modelKey() {
		return nil
	}
	return a.models.Get()
}

// modelRows are the one model control: a select of the preset's and the fetched models ending in 自定义…, and the text field for a model not in it (ModelPickerRows).
func (a *assist) modelRows(cx *core.Scope) []core.Node {
	custom := core.NewSignal(cx, false)
	known := func() []string {
		p, _ := a.catalog.Get().Lookup(a.ai().Provider)
		return KnownModels(p.Models, a.fetched())
	}
	listKey := core.NewMemo(cx, func() string { return strings.Join(known(), "\n") })
	models := core.NewMemoFunc(cx, known, slices.Equal[[]string])
	cx.Effect(func() {
		listKey.Get()
		custom.Set(false)
	})
	isCustom := func() bool {
		list := known()
		if len(list) == 0 {
			return true
		}
		if custom.Get() {
			return true
		}
		for _, m := range list {
			if m == a.ai().Model {
				return false
			}
		}
		return true
	}
	const customValue = "\x00custom"
	return []core.Node{
		// Built again only when the list changes: known reads ai_assistant, which every save bumps, and a select built again closes the list the user has open.
		core.Dynamic(func(cx *core.Scope) core.Node {
			list := models.Get()
			if len(list) == 0 {
				return core.View{}
			}
			opts := make([]ui.Option[string], 0, len(list)+1)
			for _, m := range list {
				opts = append(opts, ui.Option[string]{Value: m, Label: m})
			}
			opts = append(opts, ui.Option[string]{Value: customValue, Label: locales.ModelCustom(cx), TestID: "ai-model-custom"})
			return selectrow.Row[string]{Title: locales.Model(cx), TestID: "ai-model", Options: opts, Disabled: a.busy,
				Value: func() string {
					if isCustom() {
						return customValue
					}
					return a.ai().Model
				},
				OnChange: func(v string) {
					if v == customValue {
						custom.Set(true)
						return
					}
					custom.Set(false)
					a.setAI(SlotUpdate(core.Untracked(cx, a.catalog.Get), a.peek(), "model", v))
				}}
		}),
		core.Show{When: isCustom, Then: func(cx *core.Scope) core.Node {
			title := locales.ModelCustomTitle(cx)
			if len(core.Untracked(cx, known)) == 0 {
				title = locales.Model(cx)
			}
			return textrow.Row{Title: title, TestID: "ai-model-text", Value: func() string { return a.ai().Model }, Disabled: a.busy,
				OnCommit: func(v string) {
					custom.Set(true)
					a.setAI(SlotUpdate(core.Untracked(cx, a.catalog.Get), a.peek(), "model", v))
				}}
		}},
	}
}

// catalogRow fetches the service's models through providers.ai_models (the Linux provider socket on Linux, which holds the credential); a model not among them is replaced by the first, as useAiAssistant does.
func (a *assist) catalogRow(cx *core.Scope) core.Node {
	return row.Row{Title: locales.ServiceModels(cx), Help: []string{locales.ServiceModelsHelp(cx)}, TestID: "ai-models",
		Status: func() string {
			if a.modelsKey.Get() != a.modelKey() {
				return ""
			}
			return a.status.Get()
		},
		Control: core.Dynamic(func(cx *core.Scope) core.Node {
			text := locales.ModelsFetch(cx)
			if a.fetching.Get() {
				text = locales.ModelsFetching(cx)
			}
			return ui.Button{Text: text, Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "ai-models-fetch",
				Disabled: func() bool { return a.busy() || a.fetching.Get() || a.origin() == "" }, OnPress: a.fetchModels}
		})}
}

func (a *assist) fetchModels() {
	cx := a.cx
	key := core.Untracked(cx, a.modelKey)
	report := func(text string) {
		a.modelsKey.Set(key)
		a.models.Set(nil)
		a.status.Set(text)
	}
	origin := core.Untracked(cx, a.origin)
	if origin == "" {
		report(core.Untracked(cx, a.hint))
		return
	}
	ai := a.peek()
	usesToken := core.Untracked(cx, a.usesToken)
	token := core.Untracked(cx, a.token)
	if usesToken && !a.linuxCredentials() && strings.TrimSpace(token) == "" {
		report(locales.ModelsNeedToken(cx))
		return
	}
	params := map[string]any{"provider": ai.Provider, "endpoint": ai.Endpoint}
	if a.linuxHost() {
		if a.options != "" {
			params["options"] = a.options
		}
	} else {
		params["token"] = token
	}
	a.fetches++
	gen := a.fetches
	a.fetching.Set(true)
	var models []string
	rust.Do(cx, func(ctx context.Context) error {
		job, err := a.client.Start(ctx, providers.MethodModels, params)
		if err != nil {
			return err
		}
		return job.Wait(ctx, &models)
	}, func(err error) {
		if gen != a.fetches {
			return
		}
		a.fetching.Set(false)
		if core.Untracked(cx, a.modelKey) != key {
			return
		}
		if err != nil {
			report(locales.ModelsFailed(cx))
			return
		}
		a.modelsKey.Set(key)
		a.models.Set(models)
		a.status.Set(locales.ModelsFetched(cx, strconv.Itoa(len(models))))
		if len(models) > 0 && !contains(models, a.peek().Model) {
			a.setAI(map[string]any{"model": models[0]})
		}
	})
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// promptRows edit the custom prompt of the current slot (prompt_id): an empty one falls back to the built-in prompt, a filled one replaces it whole.
func (a *assist) promptRows(cx *core.Scope) core.Node {
	open := core.NewSignal(cx, false)
	return core.View{Style: core.Style{Padding: core.Symmetric(4, 8)}, Children: []core.Node{ui.Collapsible{
		Text: locales.Prompt(cx), Open: open.Get, OnOpenChange: open.Set, TestID: "ai-prompt",
		Content: core.View{Children: []core.Node{
			textArea{Title: locales.PromptContent(cx), Help: []string{locales.PromptHelp(cx)}, TestID: "ai-prompt-text", Disabled: a.busy,
				Status: func() string {
					switch slot, _ := a.ai().Prompt(); slot {
					case "custom_2":
						return locales.PromptSlot(cx, locales.SlotTwo(cx))
					case "custom_3":
						return locales.PromptSlot(cx, locales.SlotThree(cx))
					}
					return ""
				},
				Value: func() string {
					ai := a.ai()
					_, i := ai.Prompt()
					return ai.Prompts[i]
				},
				OnCommit: func(v string) {
					slot, _ := a.peek().Prompt()
					a.setAI(map[string]any{"prompt_" + slot: v})
				}},
		}},
	}}}
}

// testRow is 测试 AI 辅助配置: through the Linux provider, which holds the credential; elsewhere with the token the page holds, where the shell sends the request itself (macOS, Windows, iOS). Android's page has no such check.
func (a *assist) testRow(cx *core.Scope) core.Node {
	if a.platform == hostenv.PlatformAndroid {
		return nil
	}
	linux := a.linuxHost()
	return providers.Test{Service: providers.ServiceAI, Title: locales.Test(cx), TestID: "ai-test",
		Config: func() map[string]any {
			ai := a.ai()
			config := map[string]any{"provider": ai.Provider, "endpoint": ai.Endpoint, "model": ai.Model}
			if !linux {
				config["token"] = a.token()
			}
			return config
		},
		Disabled: func() bool {
			ai := a.ai()
			incomplete := a.busy() || !ai.Enabled || a.origin() == "" || strings.TrimSpace(ai.Model) == ""
			if linux {
				return incomplete
			}
			return incomplete || (a.usesToken() && strings.TrimSpace(a.token()) == "")
		}}
}

// candidateLimitShown reports whether the host lets the user choose the AI candidate count: hosts with a fixed count report it (HostCapabilities.fixed_ai_candidate_limit).
func (a *assist) candidateLimitShown() bool {
	raw, ok := a.caps.Host["fixed_ai_candidate_limit"]
	return !ok || string(raw) == "null"
}

func (a *assist) suggestGroup(cx *core.Scope) core.Node {
	opts := make([]ui.Option[string], 0, 10)
	for n := 1; n <= 10; n++ {
		s := strconv.Itoa(n)
		opts = append(opts, ui.Option[string]{Value: s, Label: s})
	}
	return row.Group{Title: locales.SuggestGroup(cx), TestID: "suggest-group", Rows: []core.Node{
		selectrow.Row[string]{Title: locales.CandidateLimit(cx), Help: []string{locales.CandidateLimitHelp(cx)}, TestID: "ai-candidate-limit", Options: opts,
			Value: func() string { return strconv.Itoa(min(max(a.ai().CandidateLimit, 1), 10)) },
			OnChange: func(v string) {
				if n, err := strconv.Atoi(v); err == nil {
					a.setAI(map[string]any{"candidate_limit": json.Number(strconv.Itoa(n))})
				}
			}, Disabled: a.busy},
	}}
}

// networkGroup is the proxy of the requests the Rust core sends for settings, accounts, downloads and credential checks; only desktops have it, the phones' requests going through their own network stacks.
func (a *assist) networkGroup(cx *core.Scope) core.Node {
	mode := func() string {
		switch m := prefs.String(a.st, "network.proxy_mode", "system")(); m {
		case "none", "custom":
			return m
		}
		return "system"
	}
	server := prefs.String(a.st, "network.proxy_server", "")
	set := func(key string, value any) {
		a.st.SetMany(map[string]any{"network.proxy_mode": core.Untracked(a.cx, mode), "network.proxy_server": core.Untracked(a.cx, server),
			"network." + key: value})
	}
	return row.Group{Title: locales.NetworkGroup(cx), Help: []string{locales.NetworkHelp(cx)}, TestID: "network-group", Rows: []core.Node{
		selectrow.Row[string]{Title: locales.Proxy(cx), Help: []string{locales.ProxyHelp(cx)}, TestID: "proxy-mode",
			Options: []ui.Option[string]{{Value: "system", Label: locales.ProxySystem(cx)}, {Value: "none", Label: locales.ProxyNone(cx)},
				{Value: "custom", Label: locales.ProxyCustom(cx)}},
			Value: mode, OnChange: func(v string) { set("proxy_mode", v) }, Disabled: a.busy},
		core.Show{When: func() bool { return mode() == "custom" }, Then: func(cx *core.Scope) core.Node {
			return textrow.Row{Title: locales.ProxyServer(cx), Help: []string{locales.ProxyServerHelp(cx)}, Placeholder: locales.ProxyServerPlaceholder(cx),
				TestID: "proxy-server", Value: server, Disabled: a.busy,
				Validate: func(v string) string { return proxyMessage(cx, ProxyIssue(v)) },
				OnCommit: func(v string) { set("proxy_server", v) }}
		}},
	}}
}

func proxyMessage(cx *core.Scope, issue int) string {
	switch issue {
	case ProxyTooLong:
		return locales.ProxyTooLong(cx)
	case ProxyCharacters:
		return locales.ProxyCharacters(cx)
	case ProxyShape:
		return locales.ProxyShape(cx)
	case ProxyScheme:
		return locales.ProxyScheme(cx)
	case ProxyCredentials:
		return locales.ProxyCredentials(cx)
	case ProxyPort:
		return locales.ProxyPort(cx)
	case ProxyPath:
		return locales.ProxyPath(cx)
	case ProxyQuery:
		return locales.ProxyQuery(cx)
	}
	return ""
}

// toolsGroup is the phones' polish test: the hosts that polish with this configuration (macOS, Windows and Linux use it only for candidates, which 测试 AI 辅助配置 answers for).
func (a *assist) toolsGroup(cx *core.Scope) core.Node {
	input := core.NewSignal(cx, "")
	output := core.NewSignal(cx, "")
	status := core.NewSignal(cx, "")
	sending := core.NewSignal(cx, false)
	copied := core.NewSignal(cx, false)
	send := func() {
		if sending.GetUntracked() {
			return
		}
		text := input.GetUntracked()
		if strings.TrimSpace(text) == "" {
			status.Set(locales.PolishNeedsText(cx))
			return
		}
		origin := core.Untracked(cx, a.origin)
		if origin == "" {
			status.Set(core.Untracked(cx, a.hint))
			return
		}
		token := core.Untracked(cx, a.token)
		if core.Untracked(cx, a.usesToken) && strings.TrimSpace(token) == "" {
			status.Set(locales.PolishNeedsToken(cx))
			return
		}
		ai := a.peek()
		params := map[string]any{"provider": ai.Provider, "endpoint": ai.Endpoint, "model": ai.Model, "prompt": PolishTestPrompt, "text": text, "token": token}
		output.Set("")
		status.Set("")
		sending.Set(true)
		var reply string
		rust.Do(cx, func(ctx context.Context) error {
			job, err := a.client.Start(ctx, providers.MethodPolish, params)
			if err != nil {
				return err
			}
			return job.Wait(ctx, &reply)
		}, func(err error) {
			sending.Set(false)
			if err != nil {
				status.Set(locales.PolishFailed(cx))
				return
			}
			output.Set(reply)
			status.Set(locales.PolishDone(cx))
		})
	}
	return row.Group{Title: locales.ToolsGroup(cx), TestID: "tools-group", Rows: []core.Node{
		textArea{Title: locales.Polish(cx), Help: []string{locales.PolishHelp(cx)}, Placeholder: locales.PolishPlaceholder(cx), TestID: "polish-input",
			Value: input.Get, OnChange: input.Set, Status: status.Get,
			Below: core.Dynamic(func(cx *core.Scope) core.Node {
				text := locales.PolishSend(cx)
				if sending.Get() {
					text = locales.PolishSending(cx)
				}
				return ui.Button{Text: text, Variant: ui.ButtonPrimary, Size: ui.SizeSmall, TestID: "polish-send",
					Disabled: func() bool { return sending.Get() || strings.TrimSpace(input.Get()) == "" }, OnPress: send}
			})},
		core.Show{When: func() bool { return output.Get() != "" }, Then: func(cx *core.Scope) core.Node {
			colors := ui.ColorsOf(cx)
			return core.View{Style: core.Style{Gap: 8, Padding: core.Symmetric(6, 12)}, Children: []core.Node{
				core.Text{ContentFunc: output.Get, Style: ui.TypeBody, Selectable: core.SelectableOn, TestID: "polish-output",
					StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} }},
				core.Dynamic(func(cx *core.Scope) core.Node {
					text := locales.PolishCopy(cx)
					if copied.Get() {
						text = locales.PolishCopied(cx)
					}
					return ui.Button{Text: text, Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "polish-copy", OnPress: func() {
						cx.SetClipboard(output.GetUntracked())
						copied.Set(true)
						cx.AfterFunc(1600*time.Millisecond, func() { copied.Set(false) })
					}}
				}),
			}}
		}},
	}}
}

// statusLine is an always visible line of a group under the row before it.
func statusLine(cx *core.Scope, text func() string, id string) core.Node {
	colors := ui.ColorsOf(cx)
	t := ui.Textf(text, 11.5, ui.Regular, colors.Muted)
	t.Style.LineHeight = 15
	t.TestID = id
	return core.View{Style: core.Style{Padding: core.Edges{Left: 12, Right: 12, Bottom: 6}}, Children: []core.Node{t}}
}
