package voice

import (
	"context"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/ai/providers"
	"msime/settings-nsgo/internal/pages/voice/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// shape is what decides which rows the page has: a change of it rebuilds the groups, while values inside the rows follow the preferences without rebuilding them, so a field keeps its focus and draft while the document saves.
type shape struct {
	provider                  string
	system, local, service    bool
	doubao, legacy, isService bool
	catalog                   bool
	polish                    bool
	polishProvider            string
	customPrompt              bool
	hold                      bool
	linuxCreds                bool
	// config, doubaoOptions and asrCreds are providerConfigVisible, doubaoOptionsVisible and asrCredentialVisible.
	config, doubaoOptions, asrCreds bool
}

func (p *page) currentShape() shape {
	c, ok := p.catalog.Get()
	promptID := p.str("polish_prompt_id")
	if promptID == "" {
		promptID = defaultPolishPrompt
	}
	return shape{
		provider: p.provider(), system: p.systemVoice(), local: p.localVoice(), service: p.serviceVoice(),
		doubao: p.doubao(), legacy: p.authMode() == "legacy", isService: c.isService(p.provider()), catalog: ok,
		polish: p.polishEnabled(), polishProvider: p.polishProvider(), customPrompt: isCustomSlot(promptID),
		hold: p.selectedHoldKey() != "", linuxCreds: p.linuxCredentials(),
		config: p.providerConfigVisible(), doubaoOptions: p.doubaoOptionsVisible(), asrCreds: p.asrCredentialVisible(),
	}
}

// asrProviderOptions are the recognition services the select offers: the catalog's in its order, then the platform's own recognizers, and a disabled entry for a stored service this platform cannot run, so the select still says what is stored.
func (p *page) asrProviderOptions(cx *core.Scope, s shape) []ui.Option[string] {
	var out []ui.Option[string]
	for _, pr := range p.cat().ASR {
		out = append(out, ui.Option[string]{Value: pr.ID, Label: pr.Title, TestID: "asr-provider-option-" + pr.ID})
	}
	disabled := func() bool { return true }
	switch {
	case p.macos:
		out = append(out, ui.Option[string]{Value: "system", Label: locales.SystemMacOS(cx), TestID: "asr-provider-option-system"})
	case p.windows:
		out = append(out, ui.Option[string]{Value: "system", Label: locales.SystemWindows(cx), TestID: "asr-provider-option-system"})
	}
	if p.localAvailable() {
		out = append(out, ui.Option[string]{Value: "local", Label: locales.LocalModel(cx), TestID: "asr-provider-option-local"})
	} else if s.provider == "local" {
		out = append(out, ui.Option[string]{Value: "local", Label: locales.LocalUnavailable(cx), Disabled: disabled, TestID: "asr-provider-option-local"})
	}
	if p.android {
		out = append(out, ui.Option[string]{Value: "system", Label: locales.SystemAndroid(cx), TestID: "asr-provider-option-system"})
	}
	if !p.native() && s.provider == "system" {
		out = append(out, ui.Option[string]{Value: "system", Label: locales.SystemUnavailable(cx), Disabled: disabled, TestID: "asr-provider-option-system"})
	}
	known := false
	for _, o := range out {
		known = known || o.Value == s.provider
	}
	if !known && s.catalog && s.provider != "" {
		out = append(out, ui.Option[string]{Value: s.provider, Label: locales.ProviderUnavailable(cx, s.provider), Disabled: disabled, TestID: "asr-provider-option-unknown"})
	}
	return out
}

// documentationRow opens a service's API key documentation, where the shell can open a browser.
func (p *page) documentationRow(cx *core.Scope, label string, pr preset, id string) core.Node {
	if pr.Documentation == "" || p.shell == nil || !p.shell.Can(platform.CanOpenURL) {
		return nil
	}
	problem := core.NewSignal(cx, "")
	url := pr.Documentation
	return buttonRow(locales.Documentation(cx, label), nil, locales.Open(cx), ui.ButtonSecondary,
		func() { problem.Set(""); p.openURL(url, func(r string) { problem.Set(locales.OpenFailed(cx, r)) }) },
		nil, nil, problem.Get, id)
}

// tokenLabel names the recognition credential: Doubao's new console uses an API key, everything else a token.
func tokenLabel(cx *core.Scope, provider, authMode string) string {
	if provider == "doubao" && authMode != "legacy" {
		return locales.DoubaoAPIKey(cx)
	}
	return locales.AsrToken(cx)
}

// asrRows are the recognition service's settings (VoiceAsrProviderSettingsSection): its documentation, model, Doubao's authentication, endpoint, credentials and resource id. With fold, the endpoint, model, resource id and advanced rows go under 更多选项, as the desktop 服务配置 view lays them out.
func (p *page) asrRows(cx *core.Scope, s shape, fold bool, advanced []core.Node) []core.Node {
	if !p.showProviderSettings() || (!s.service && !s.doubao) {
		return nil
	}
	pr, _ := p.cat().asr(s.provider)
	var doc, model, endpoint, resource, auth core.Node
	var credentials []core.Node
	if s.service {
		doc = p.documentationRow(cx, locales.AsrService(cx), pr, "asr-documentation")
	}
	if s.service && !s.doubao {
		model = picker{Title: locales.AsrModel(cx), Help: []string{locales.AsrModelHelp(cx)}, CustomTitle: locales.CustomModel(cx),
			Options: modelOptions(pr.Models, "asr-model"), Value: func() string { return p.str("asr_model") },
			OnChange: p.setString("asr_model"), MaxBytes: 256, Disabled: p.busy, TestID: "asr-model"}
	}
	if !p.linux && s.service {
		if s.doubao {
			endpoint = p.doubaoEndpointRows(cx)
		} else {
			endpoint = field{Title: locales.AsrEndpoint(cx), Help: []string{locales.EndpointDefaultHelp(cx)}, Value: func() string { return p.str("asr_endpoint") },
				Check: p.endpointCheck(false), OnCommit: p.setString("asr_endpoint"), Disabled: p.busy, TestID: "asr-endpoint"}
		}
		if s.doubao && s.legacy {
			credentials = append(credentials, field{Title: locales.DoubaoAppKey(cx), Help: []string{locales.DoubaoAppKeyHelp(cx)}, Masked: true,
				Value: func() string { return p.str("asr_app_key") }, Check: p.credentialCheck(s.provider), OnCommit: p.setString("asr_app_key"),
				Disabled: p.busy, TestID: "asr-app-key"})
		}
		credentials = append(credentials, field{Title: tokenLabel(cx, s.provider, p.authModeOf(s)), Help: []string{locales.LocalOnlyHelp(cx)}, Masked: true,
			Value: func() string { return p.str("asr_token") }, Check: p.credentialCheck(s.provider), OnCommit: p.setString("asr_token"),
			Disabled: p.busy, TestID: "asr-token"})
	}
	if s.service && s.doubao {
		resource = field{Title: locales.DoubaoResourceID(cx), Help: []string{locales.DoubaoResourceIDHelp(cx)}, MaxBytes: 256,
			Value: func() string { return p.str("asr_resource_id") }, OnCommit: p.setString("asr_resource_id"), Disabled: p.busy, TestID: "asr-resource-id"}
	}
	if s.doubao {
		help := locales.DoubaoAuthHelp(cx)
		if p.linux {
			help = locales.DoubaoAuthHelpLinux(cx)
		}
		auth = selectrow.Row[string]{Title: locales.DoubaoAuth(cx), Help: []string{help}, TestID: "doubao-auth",
			Options: options("doubao-auth", [2]string{"api_key", locales.DoubaoAuthAPIKey(cx)}, [2]string{"legacy", locales.DoubaoAuthLegacy(cx)}),
			Value:   p.authMode, Disabled: p.busy,
			OnChange: func(v string) {
				if v != "legacy" {
					v = "api_key"
				}
				p.set(map[string]any{"doubao_auth_mode": v})
			}}
	}
	if fold {
		folded := nonNil(append([]core.Node{endpoint, model, resource}, advanced...)...)
		rows := nonNil(append([]core.Node{doc, auth}, credentials...)...)
		if len(folded) > 0 {
			// Whether a value differs from its default is known once the catalog is: until then the fold is the group's own, and closed.
			m := more{Rows: folded, TestID: "asr-more"}
			if s.catalog {
				m.State = p.folded("asr", func() bool { return p.advancedChanged(s) })
			}
			rows = append(rows, m)
		}
		return rows
	}
	return nonNil(append(append([]core.Node{doc, model, auth, endpoint}, credentials...), resource)...)
}

// authModeOf is the Doubao authentication of s.
func (p *page) authModeOf(s shape) string {
	if s.legacy {
		return "legacy"
	}
	return "api_key"
}

// advancedChanged reports whether a folded value differs from its default (an endpoint other than the service's, a Doubao resource id other than client-core's), so 更多选项 opens with it shown.
func (p *page) advancedChanged(s shape) bool {
	endpoint := strings.TrimSpace(p.str("asr_endpoint"))
	resource := strings.TrimSpace(p.str("asr_resource_id"))
	return (endpoint != "" && endpoint != p.cat().asrEndpoint(s.provider)) ||
		(s.doubao && resource != "" && resource != defaults["asr_resource_id"])
}

// modelOptions are a service's suggested models, each once.
func modelOptions(models []string, id string) []ui.Option[string] {
	seen := map[string]bool{}
	var out []ui.Option[string]
	for _, m := range models {
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, ui.Option[string]{Value: m, Label: m, TestID: sub(id, "option-"+m)})
	}
	return out
}

// doubaoEndpointRows choose Doubao's endpoint with one control (DoubaoStreamEndpointSection): the streaming presets and 自定义地址, with a field for the address while it is custom. An empty address is Doubao's default, so the select shows that preset rather than custom; typing a preset's address keeps the field open.
func (p *page) doubaoEndpointRows(cx *core.Scope) core.Node {
	c := p.cat()
	presetID := func() string {
		endpoint := strings.TrimSpace(p.str("asr_endpoint"))
		if endpoint == "" {
			endpoint = c.asrEndpoint("doubao")
		}
		return c.doubaoEndpointID(endpoint)
	}
	requested := core.NewSignal(cx, false)
	custom := func() bool { return requested.Get() || presetID() == customEndpoint }
	var opts []ui.Option[string]
	for _, e := range c.DoubaoStreamEndpoints {
		opts = append(opts, ui.Option[string]{Value: e.ID, Label: e.Title, TestID: "doubao-endpoint-option-" + e.ID})
	}
	opts = append(opts, ui.Option[string]{Value: customEndpoint, Label: locales.CustomEndpoint(cx), TestID: "doubao-endpoint-option-custom"})
	sel := selectrow.Row[string]{Title: locales.StreamEndpoint(cx), Help: []string{locales.StreamEndpointHelp(cx)}, Options: opts,
		Disabled: p.busy, TestID: "doubao-endpoint",
		Value: func() string {
			if custom() {
				return customEndpoint
			}
			return presetID()
		},
		OnChange: func(v string) {
			requested.Set(v == customEndpoint)
			if endpoint, ok := c.doubaoEndpoint(v); ok {
				p.set(map[string]any{"asr_endpoint": endpoint})
			}
		}}
	address := field{Title: locales.CustomEndpointAddress(cx), Help: []string{locales.DoubaoEndpointDefaultHelp(cx)},
		Value: func() string { return p.str("asr_endpoint") }, Check: p.endpointCheck(true), Disabled: p.busy, TestID: "doubao-endpoint-address",
		OnCommit: func(v string) {
			requested.Set(true)
			p.set(map[string]any{"asr_endpoint": v})
		}}
	return core.View{Children: []core.Node{sel, core.Show{When: custom, Then: func(*core.Scope) core.Node { return address }}}}
}

// doubaoOptionRows are Doubao's recognition switches and hotword table (DoubaoOptionsRows); without punctuation where the page shows 自动添加标点 elsewhere.
func (p *page) doubaoOptionRows(cx *core.Scope, punctuation bool) []core.Node {
	rows := []core.Node{switchrow.Row{Title: locales.DoubaoItn(cx), Checked: func() bool { return p.flag("doubao_enable_itn", true) },
		OnChange: p.setBool("doubao_enable_itn"), Disabled: p.busy, TestID: "doubao-itn"}}
	if punctuation {
		rows = append(rows, switchrow.Row{Title: locales.DoubaoPunc(cx), Checked: func() bool { return p.flag("doubao_enable_punc", true) },
			OnChange: p.setBool("doubao_enable_punc"), Disabled: p.busy, TestID: "doubao-punc"})
	}
	return append(rows,
		switchrow.Row{Title: locales.DoubaoDdc(cx), Checked: func() bool { return p.flag("doubao_enable_ddc", false) },
			OnChange: p.setBool("doubao_enable_ddc"), Disabled: p.busy, TestID: "doubao-ddc"},
		field{Title: locales.DoubaoBoosting(cx), MaxBytes: 4096, Value: func() string { return p.str("doubao_boosting_table_id") },
			OnCommit: p.setString("doubao_boosting_table_id"), Disabled: p.busy, TestID: "doubao-boosting"})
}

// doubaoOptionsHelp says where Doubao's options go.
func (p *page) doubaoOptionsHelp(cx *core.Scope) string {
	if p.linux {
		return locales.DoubaoOptionsHelpLinux(cx)
	}
	return locales.DoubaoOptionsHelp(cx)
}

// tester runs a configuration check (test_voice_credential) on the saved preferences, the configuration the input method resolves exactly as it records with. Its result stays until the preferences change.
type tester struct {
	p       *page
	service string
	running *core.Signal[bool]
	result  *core.Signal[testResult]
}

type testResult struct {
	ok       bool
	message  string
	revision uint64
}

func newTester(cx *core.Scope, p *page, service string) *tester {
	return &tester{p: p, service: service, running: core.NewSignal(cx, false), result: core.NewSignal(cx, testResult{})}
}

// shown is the result while the preferences are those it tested.
func (t *tester) shown() testResult {
	r := t.result.Get()
	if r.message == "" || r.revision != t.p.st.Revision() || t.p.st.Dirty() {
		return testResult{}
	}
	return r
}

func (t *tester) run() {
	p := t.p
	cx := p.cx
	if t.running.GetUntracked() {
		return
	}
	t.running.Set(true)
	revision := p.st.Revision()
	request := map[string]any{"preferences_directory": p.dir, "service": t.service}
	client := p.client
	rust.Do(cx, func(ctx context.Context) error {
		var out struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		}
		job, err := client.Start(ctx, MethodTestCredential, request)
		if err == nil {
			err = job.Wait(ctx, &out)
		}
		cx.Post(func() {
			t.running.Set(false)
			if err != nil {
				t.result.Set(testResult{message: locales.TestFailed(cx, err.Error()), revision: revision})
				return
			}
			t.result.Set(testResult{ok: out.OK, message: out.Message, revision: revision})
		})
		return nil
	}, nil)
}

// row is the check's button with its result: a success under the title, a failure as a problem. Disabled while what it needs is missing, and while an edit is still being saved, since it checks the saved file.
func (t *tester) row(cx *core.Scope, title string, help []string, missing func() bool, id string) core.Node {
	p := t.p
	label := func() string {
		if t.running.Get() {
			return locales.Testing(cx)
		}
		return locales.Test(cx)
	}
	return buttonRowFunc(title, help, label, func() { t.run() },
		func() bool { return p.busy() || p.st.Dirty() || t.running.Get() || missing() },
		func() string {
			if r := t.shown(); r.ok {
				return r.message
			}
			return ""
		},
		func() string {
			if r := t.shown(); !r.ok {
				return r.message
			}
			return ""
		}, id)
}

// buttonRowFunc is buttonRow with a label that changes.
func buttonRowFunc(title string, help []string, label func() string, onPress func(), disabled func() bool, status, problem func() string, id string) core.Node {
	return rowWith(title, help, status, problem, disabled, id, core.Dynamic(func(*core.Scope) core.Node {
		return ui.Button{Text: label(), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, OnPress: onPress, Disabled: disabled, TestID: sub(id, "button")}
	}))
}

// asrTestRow checks the recognition service with a second of synthetic silence, on Windows and macOS (VoiceAsrServiceTestSection).
func (p *page) asrTestRow(cx *core.Scope, s shape, t *tester) core.Node {
	if !(p.windows || p.macos) || !s.isService || !p.canTest() {
		return nil
	}
	title := locales.TestAsr(cx)
	if s.doubao {
		title = locales.TestDoubao(cx)
	}
	return t.row(cx, title, []string{locales.TestAsrHelp(cx)}, func() bool {
		return strings.TrimSpace(p.str("asr_token")) == "" || (p.doubao() && p.authMode() == "legacy" && strings.TrimSpace(p.str("asr_app_key")) == "")
	}, "asr-test")
}

// maxModelPathBytes is the model path limit of the preferences store and the runtime options (voice_provider_options in voice.rs): a longer path is not sent, and the voice service reports the model unavailable.
const maxModelPathBytes = 4096

// linuxAsrTestRow asks the Linux voice service to check the recognition configuration (asrProviderCredentialTestConfig), as providers.test_api_credential sends it to voice.sock: the service holds the credentials, so the page sends only what selects and shapes them. Local recognition has no credential to check, so the service checks the chosen model directory, and the check waits until one is chosen.
func (p *page) linuxAsrTestRow(cx *core.Scope) core.Node {
	if !p.linuxTests() {
		return nil
	}
	return providers.Test{Service: "voice.asr", Title: locales.TestAsr(cx), TestID: "asr-linux-test", Config: p.linuxAsrTestConfig,
		Disabled: func() bool { return p.busy() || (p.provider() == "local" && p.str("asr_model_path") == "") }}
}

func (p *page) linuxAsrTestConfig() map[string]any {
	config := map[string]any{
		"asr_provider":       p.provider(),
		"asr_model":          p.str("asr_model"),
		"asr_resource_id":    p.str("asr_resource_id"),
		"doubao_auth_mode":   p.authMode(),
		"doubao_enable_itn":  p.flag("doubao_enable_itn", true),
		"doubao_enable_punc": p.flag("doubao_enable_punc", true),
		"doubao_enable_ddc":  p.flag("doubao_enable_ddc", false),
	}
	if p.provider() == "local" {
		if path := p.str("asr_model_path"); path != "" && len(path) <= maxModelPathBytes {
			config["asr_model_path"] = path
		}
	}
	return config
}

// linuxPolishTestRow asks the Linux voice service to check the polish configuration (polishProviderCredentialTestConfig) with the credential it keeps for the service.
func (p *page) linuxPolishTestRow(cx *core.Scope) core.Node {
	if !p.linuxTests() {
		return nil
	}
	return providers.Test{Service: "voice.polish", Title: locales.TestPolish(cx), TestID: "polish-linux-test",
		Config: func() map[string]any {
			return map[string]any{"polish_provider": p.polishProvider(), "polish_model": p.str("polish_model")}
		},
		Disabled: func() bool { return p.busy() || !p.polishEnabled() }}
}

// linuxTests reports whether the Linux checks run here: the core routes providers.test_api_credential to the voice service on Linux.
func (p *page) linuxTests() bool { return p.linux && p.has(providers.MethodTest) }
