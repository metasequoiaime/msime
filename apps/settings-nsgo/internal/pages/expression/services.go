package expression

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/ai/providers"
	"msime/settings-nsgo/internal/pages/expression/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/textrow"
)

// The core methods the services read: the custom endpoint's hint (translation::endpoint_issue) and, for the AI service, the AI page's provider catalog and endpoint check.
const (
	MethodEndpointIssue = "translation_endpoint_issue"
	MethodAICatalog     = "ai_provider_catalog"
	MethodAIEndpoint    = "ai_endpoint_check"
)

// providersTab is 翻译服务: the service choice in its own group (desktop), the chosen service's settings, and the embedded offline model.
func (p *page) providersTab(cx *core.Scope) core.Node {
	var groups []core.Node
	if !p.ios() {
		groups = append(groups, row.Group{Title: locales.ServiceGroup(cx), TestID: "service-group", Rows: []core.Node{p.serviceRow(cx)}})
	}
	// The chosen service's group is built again only when the service or the language changes: p.service reads the preferences, which every save bumps, and a group built again mid-edit would drop the draft in its fields.
	service := core.NewMemo(cx, p.service)
	groups = append(groups, core.Dynamic(func(cx *core.Scope) core.Node {
		chosen := service.Get()
		i18n.Language(cx)
		return core.Untracked(cx, func() core.Node {
			switch chosen {
			case ServiceAI:
				return p.aiGroup(cx)
			case ServiceTencent:
				return p.tencentGroup(cx)
			case ServiceNiuTrans:
				return p.niutransGroup(cx)
			case ServiceCustom:
				return p.customGroup(cx)
			}
			return core.View{}
		})
	}))
	if p.desktop() {
		groups = append(groups, p.localGroup(cx))
	}
	return tab(TabProviders, groups...)
}

// serviceRow is the service choice, the only place a service is turned on; none is named by what still glosses without one (TranslationServiceSelectorSection).
func (p *page) serviceRow(cx *core.Scope) core.Node {
	fallback := p.host.OfflineFallback()
	none := locales.ServiceOff(cx)
	switch fallback {
	case FallbackSystem:
		none = locales.ServiceSystem(cx)
	case FallbackDictionary:
		none = locales.ServiceDictionary(cx)
	}
	opts := []ui.Option[string]{{Value: ServiceNone, Label: none, TestID: "service-none"}, {Value: ServiceTencent, Label: locales.ServiceTencent(cx), TestID: "service-tencent"},
		{Value: ServiceNiuTrans, Label: locales.ServiceNiuTrans(cx), TestID: "service-niutrans"}, {Value: ServiceCustom, Label: locales.ServiceCustom(cx), TestID: "service-custom"}}
	if p.host.AIGeneration {
		opts = append(opts, ui.Option[string]{Value: ServiceAI, Label: locales.ServiceAI(cx), TestID: "service-ai"})
	}
	if p.desktop() {
		opts = append(opts, ui.Option[string]{Value: ServiceAccount, Label: locales.ServiceAccount(cx), TestID: "service-account"})
	}
	// The row is built again only when its help changes: p.service reads the preferences, which every save bumps, and a select built again closes the list the user has open.
	ai := core.NewMemo(cx, func() bool { return p.service() == ServiceAI })
	return core.Dynamic(func(cx *core.Scope) core.Node {
		var help []string
		switch {
		case ai.Get():
			help = []string{locales.ServiceAIHelp(cx)}
		case fallback == FallbackSystem:
			help = []string{locales.ServiceSystemHelp(cx)}
		case fallback == FallbackDictionary:
			help = []string{locales.ServiceDictionaryHelp(cx)}
		}
		return selectrow.Row[string]{Title: locales.Service(cx), Help: help, TestID: "translation-service", Options: opts,
			Value: p.service, OnChange: p.setService, Disabled: func() bool { return p.busy() || !p.tr().Candidates }}
	})
}

// aiGroup is the AI service: it reuses the AI 辅助 page's provider, endpoint, token and model, which it only names here, with their check.
func (p *page) aiGroup(cx *core.Scope) core.Node {
	type aiState struct {
		Provider, Model, Endpoint, Token string
		Tokens                           map[string]any
	}
	read := func() aiState {
		m, _ := p.st.Get("ai_assistant").(map[string]any)
		s := aiState{Provider: "deepseek", Model: "deepseek-v4-flash", Endpoint: "https://api.deepseek.com/chat/completions"}
		if v, ok := m["provider"].(string); ok {
			s.Provider = v
		}
		if v, ok := m["model"].(string); ok {
			s.Model = v
		}
		if v, ok := m["endpoint"].(string); ok {
			s.Endpoint = v
		}
		if v, ok := m["token"].(string); ok {
			s.Token = v
		}
		s.Tokens, _ = m["tokens"].(map[string]any)
		return s
	}
	type catalogEntry struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		UsesToken bool   `json:"uses_token"`
	}
	catalog := core.NewSignalFunc[[]catalogEntry](cx, nil, nil)
	if p.client != nil && p.client.Has(MethodAICatalog) {
		var out []catalogEntry
		client := p.client
		rust.Do(cx, func(ctx context.Context) error { return client.Call(ctx, MethodAICatalog, nil, &out) }, func(err error) {
			if err == nil {
				catalog.Set(out)
			}
		})
	}
	type check struct {
		Origin   *string `json:"origin"`
		endpoint string
	}
	origin := core.NewResource(cx, func() (string, bool) {
		e := read().Endpoint
		return e, e != "" && p.client != nil && p.client.Has(MethodAIEndpoint)
	}, func(ctx context.Context, endpoint string, _ core.ResourceInfo) (check, error) {
		var out check
		err := p.client.Call(ctx, MethodAIEndpoint, endpoint, &out)
		out.endpoint = endpoint
		return out, err
	})
	originOf := func() string {
		v, ok := origin.Get()
		if !ok || v.Origin == nil || v.endpoint != read().Endpoint {
			return ""
		}
		return *v.Origin
	}
	usesToken := func() bool {
		provider := read().Provider
		for _, e := range catalog.Get() {
			if e.ID == provider {
				return e.UsesToken
			}
		}
		return provider != "ollama"
	}
	// The token host-api fills the AI column with: stored under the endpoint's origin, else the legacy single token; none for a service that does not authenticate.
	token := func() string {
		o := originOf()
		if o == "" || !usesToken() {
			return ""
		}
		s := read()
		if t, ok := s.Tokens[o].(string); ok {
			return t
		}
		return s.Token
	}
	ready := func() bool {
		return originOf() != "" && strings.TrimSpace(read().Model) != "" && (strings.TrimSpace(token()) != "" || !usesToken() || p.linuxHost())
	}
	summary := func() string {
		s := read()
		title := s.Provider
		for _, e := range catalog.Get() {
			if e.ID == s.Provider {
				title = e.Title
			}
		}
		model := s.Model
		if model == "" {
			model = locales.AiUnconfigured(cx)
		}
		return title + " · " + model
	}
	linux := p.linuxHost()
	return row.Group{Title: locales.AiGroup(cx), TestID: "ai-translation-group", Rows: []core.Node{
		row.Row{Title: locales.AiSummary(cx), TestID: "ai-translation-summary", Status: summary,
			Problem: func() string {
				if ready() {
					return ""
				}
				return locales.AiNotReady(cx)
			}},
		providers.Test{Service: providers.ServiceAITrans, Title: locales.AiTest(cx), TestID: "ai-translation-test",
			Config: func() map[string]any {
				s := read()
				config := map[string]any{"provider": s.Provider, "endpoint": s.Endpoint, "model": s.Model}
				if !linux {
					config["token"] = token()
				}
				return config
			},
			Disabled: func() bool { return !p.tr().Candidates || !ready() }},
	}}
}

// tencentIssueMessage names a Tencent credential issue.
func tencentIssueMessage(cx *core.Scope, issue int) string {
	switch issue {
	case IssueTooLong:
		return locales.IssueTooLong(cx)
	case IssueSecretID:
		return locales.IssueSecretID(cx)
	case IssueSecretKey:
		return locales.IssueSecretKey(cx)
	case IssueRegionTooLong:
		return locales.IssueRegionTooLong(cx)
	case IssueRegion:
		return locales.IssueRegion(cx)
	}
	return ""
}

// tencentGroup is Tencent Cloud: on Linux the provider file's credential; elsewhere the preferences' SecretId, SecretKey and region, with their warnings and, on macOS and Windows, the check.
func (p *page) tencentGroup(cx *core.Scope) core.Node {
	if p.linuxHost() {
		return p.linuxTencentGroup(cx)
	}
	tr := p.tr
	available := func() bool { return tr().Candidates }
	issue := func() int { t := tr(); return TencentIssue(t.TencentID, t.TencentKey, t.TencentRegion) }
	rows := []core.Node{
		providers.Secret{Title: locales.SecretID(cx), Label: "腾讯云 SecretId", Placeholder: "AKIDxxxxxxxxxxxxxxxx", TestID: "tencent-id",
			Stored: func() bool { return tr().TencentID != "" }, OnCommit: func(v string) { p.st.Set("tencent_tmt.secret_id", v) },
			OnClear: func() { p.st.Set("tencent_tmt.secret_id", "") }, Disabled: func() bool { return p.busy() || !available() }},
		providers.Secret{Title: locales.SecretKey(cx), Label: "腾讯云 SecretKey", TestID: "tencent-key",
			Stored: func() bool { return tr().TencentKey != "" }, OnCommit: func(v string) { p.st.Set("tencent_tmt.secret_key", v) },
			OnClear: func() { p.st.Set("tencent_tmt.secret_key", "") }, Disabled: func() bool { return p.busy() || !available() }},
		// Requests always go to the nearest tmt.tencentcloudapi.com and the region only travels in a header, an empty one counting as Guangzhou, so it is folded away; a region that fails the check opens it.
		more(cx, "tencent-more", TencentIssue("", "", core.Untracked(cx, func() string { return tr().TencentRegion })) != IssueNone,
			textrow.Row{Title: locales.Region(cx), Placeholder: locales.RegionPlaceholder(cx), TestID: "tencent-region",
				Value: func() string { return tr().TencentRegion }, OnCommit: func(v string) { p.st.Set("tencent_tmt.region", v) },
				Disabled: func() bool { return p.busy() || !available() }}),
	}
	if p.macos() || p.windows() {
		rows = append(rows, providers.Test{Service: providers.ServiceTencent, Title: locales.TencentTest(cx), TestID: "tencent-test",
			Config: func() map[string]any {
				t := tr()
				return map[string]any{"secret_id": t.TencentID, "secret_key": t.TencentKey, "region": t.TencentRegion}
			},
			Disabled: func() bool { return !available() || issue() != IssueNone }})
	}
	rows = append(rows, line(cx, func() string {
		if !available() {
			return ""
		}
		if i := issue(); i != IssueNone {
			return tencentIssueMessage(cx, i)
		}
		t := tr()
		if !t.CustomEnabled && !SecretConfigured(t.TencentID) && !SecretConfigured(t.TencentKey) {
			switch p.host.OfflineFallback() {
			case FallbackSystem:
				return locales.TencentMissingSystem(cx)
			case FallbackDictionary:
				return locales.TencentMissingDictionary(cx)
			}
			return locales.TencentMissing(cx)
		}
		return ""
	}, true, "tencent-warning"))
	return row.Group{Title: locales.TencentGroup(cx), Help: []string{locales.TencentHelp(cx)}, Rows: rows, TestID: "tencent-group"}
}

// linuxTencentGroup is the Linux Tencent Cloud credential in tencent-provider.json: never filled back in, a blank secret keeping the stored one (LinuxTencentCredentialsSection).
func (p *page) linuxTencentGroup(cx *core.Scope) core.Node {
	group := func(rows ...core.Node) core.Node {
		return row.Group{Title: locales.TencentGroup(cx), Help: []string{locales.LinuxTencentHelp(cx)}, Rows: rows, TestID: "tencent-group"}
	}
	if p.linux == nil {
		return group(line(cx, func() string { return locales.LinuxTencentUnavailable(cx) }, false, "tencent-linux-unavailable"))
	}
	l := p.linux
	id := core.NewSignal(cx, "")
	key := core.NewSignal(cx, "")
	region := core.NewSignalFunc[*string](cx, nil, nil)
	stored := func() bool { s := l.Status(); return s != nil && s.Tencent != nil }
	regionValue := func() string {
		if r := region.Get(); r != nil {
			return *r
		}
		if s := l.Status(); s != nil && s.Tencent != nil {
			return s.Tencent.Region
		}
		return "ap-guangzhou"
	}
	status := func() string {
		s := l.Status()
		switch {
		case s != nil && s.TencentInvalid:
			return locales.LinuxTencentInvalid(cx)
		case stored():
			return locales.LinuxTencentStored(cx)
		}
		return ""
	}
	save := func() {
		i, k, r := id.GetUntracked(), key.GetUntracked(), core.Untracked(cx, regionValue)
		params := map[string]any{"region": r}
		if strings.TrimSpace(i) != "" {
			params["secret_id"] = i
		}
		if strings.TrimSpace(k) != "" {
			params["secret_key"] = k
		}
		l.Run(providers.KindTencent, providers.MethodLinuxSaveTencent, params, providers.SavedMessage(cx), func() {
			// Only what was saved empties; what the user typed while it saved stays.
			if id.GetUntracked() == i {
				id.Set("")
			}
			if key.GetUntracked() == k {
				key.Set("")
			}
			if rr := region.GetUntracked(); rr != nil && *rr == r {
				region.Set(nil)
			}
		})
	}
	return core.Show{When: func() bool { return p.tr().Candidates }, Else: func(cx *core.Scope) core.Node {
		return group(line(cx, func() string { return locales.LinuxTencentUnavailable(cx) }, false, "tencent-linux-unavailable"))
	}, Then: func(cx *core.Scope) core.Node {
		return group(
			line(cx, status, false, "tencent-linux-status"),
			providers.Secret{Title: locales.SecretID(cx), Label: "腾讯云 SecretId", TestID: "tencent-id", Draft: id.Get, OnDraftChange: id.Set},
			providers.Secret{Title: locales.SecretKey(cx), Label: "腾讯云 SecretKey", TestID: "tencent-key", Draft: key.Get, OnDraftChange: key.Set},
			more(cx, "tencent-more", TencentIssue("", "", core.Untracked(cx, regionValue)) != IssueNone,
				textrow.Row{Title: locales.Region(cx), Placeholder: locales.RegionPlaceholder(cx), TestID: "tencent-region",
					Value: regionValue, OnCommit: func(v string) { region.Set(&v) }}),
			providers.Actions{Linux: l, Kind: providers.KindTencent, TestID: "tencent-credential", Stored: stored,
				SaveDisabled: func() bool {
					return !stored() && (strings.TrimSpace(id.Get()) == "" || strings.TrimSpace(key.Get()) == "")
				},
				OnSave: save,
				OnClear: func() {
					l.Run(providers.KindTencent, providers.MethodLinuxClearTencent, nil, providers.ClearedMessage(cx), nil)
				}},
			providers.Test{Service: providers.ServiceTencent, Title: locales.TencentTest(cx), TestID: "tencent-test",
				Config: func() map[string]any { return map[string]any{} }},
		)
	}}
}

// niutransGroup is NiuTrans: the App ID, the API Key and the check.
func (p *page) niutransGroup(cx *core.Scope) core.Node {
	tr := p.tr
	available := func() bool { return tr().Candidates }
	return row.Group{Title: locales.NiutransGroup(cx), Help: []string{locales.NiutransHelp(cx)}, TestID: "niutrans-group", Rows: []core.Node{
		textrow.Row{Title: locales.AppID(cx), TestID: "niutrans-app", Value: func() string { return tr().NiuAppID },
			OnCommit: func(v string) { p.st.Set("niutrans.app_id", v) }, Disabled: func() bool { return p.busy() || !available() }},
		providers.Secret{Title: locales.ApiKey(cx), Label: "NiuTrans API Key", TestID: "niutrans-key",
			Stored: func() bool { return tr().NiuKey != "" }, OnCommit: func(v string) { p.st.Set("niutrans.apikey", v) },
			OnClear: func() { p.st.Set("niutrans.apikey", "") }, Disabled: func() bool { return p.busy() || !available() }},
		providers.Test{Service: providers.ServiceNiuTrans, Title: locales.NiutransTest(cx), TestID: "niutrans-test",
			Config: func() map[string]any { t := tr(); return map[string]any{"app_id": t.NiuAppID, "apikey": t.NiuKey} },
			Disabled: func() bool {
				t := tr()
				return !available() || strings.TrimSpace(t.NiuAppID) == "" || strings.TrimSpace(t.NiuKey) == ""
			}},
	}}
}

// customGroup is the user's own translation endpoint: a DeepLX-compatible service, or DeepL's official API with its Auth Key, with the core's hint for the endpoint (translation::endpoint_issue) and the check.
func (p *page) customGroup(cx *core.Scope) core.Node {
	tr := p.tr
	available := func() bool { return tr().Candidates }
	type issue struct {
		Issue    string `json:"issue"`
		Accepted bool   `json:"accepted"`
		endpoint string
	}
	endpointIssue := core.NewResource(cx, func() (string, bool) {
		return tr().CustomEndpoint, p.client != nil && p.client.Has(MethodEndpointIssue)
	}, func(ctx context.Context, endpoint string, _ core.ResourceInfo) (issue, error) {
		var out issue
		err := p.client.Call(ctx, MethodEndpointIssue, endpoint, &out)
		out.endpoint = endpoint
		return out, err
	})
	problem := func() string {
		v, ok := endpointIssue.Get()
		if !ok || v.endpoint != tr().CustomEndpoint {
			return ""
		}
		return v.Issue
	}
	keyMissing := func() bool { t := tr(); return DeepLKeyMissing(t.CustomEndpoint, t.CustomKey) }
	return row.Group{Title: locales.CustomGroup(cx), Help: []string{locales.CustomHelp(cx)}, TestID: "custom-group", Rows: []core.Node{
		textrow.Row{Title: locales.CustomEndpoint(cx), Placeholder: locales.CustomEndpointPlaceholder(cx), TestID: "custom-endpoint",
			Value: func() string { return tr().CustomEndpoint }, OnCommit: func(v string) { p.st.Set("custom_translation.endpoint", v) },
			Disabled: func() bool { return p.busy() || !available() }},
		line(cx, func() string {
			if !available() {
				return ""
			}
			return problem()
		}, true, "custom-endpoint-issue"),
		providers.Secret{Title: locales.ApiKey(cx), Label: "自定义翻译 API Key", TestID: "custom-key",
			Stored: func() bool { return tr().CustomKey != "" }, OnCommit: func(v string) { p.st.Set("custom_translation.api_key", v) },
			OnClear: func() { p.st.Set("custom_translation.api_key", "") }, Disabled: func() bool { return p.busy() || !available() }},
		line(cx, func() string {
			if available() && keyMissing() {
				return locales.CustomDeepLKey(cx)
			}
			return ""
		}, true, "custom-key-issue"),
		providers.Test{Service: providers.ServiceCustom, Title: locales.CustomTest(cx), TestID: "custom-test",
			Config: func() map[string]any {
				t := tr()
				return map[string]any{"endpoint": t.CustomEndpoint, "api_key": t.CustomKey}
			},
			Disabled: func() bool { return !available() || problem() != "" || keyMissing() || tr().CustomEndpoint == "" }},
	}}
}
