package voice

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/voice/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
)

// The Linux provider credential methods of msime-settings-host (linux_credentials.rs), the Tauri shell's provider_credentials_status, save_voice_provider_credential and clear_voice_provider_credential commands with the same parameters: Linux keeps the voice credentials in voice-provider.json of the user's configuration directory, which only the voice service reads, never in the preferences.
const (
	MethodCredentialStatus = "linux.provider_credentials_status"
	MethodSaveVoiceCred    = "linux.save_voice_credential"
	MethodClearVoiceCred   = "linux.clear_voice_credential"
)

// storedVoiceCredential is a saved voice entry as the page may see it: never its secret.
type storedVoiceCredential struct {
	Provider   string
	Model      string
	Endpoint   string
	ResourceID *string
	AuthMode   *string
}

func (c *storedVoiceCredential) UnmarshalJSON(data []byte) error {
	var raw struct {
		Provider        string  `json:"provider"`
		Model           string  `json:"model"`
		Endpoint        string  `json:"endpoint"`
		ResourceID      *string `json:"resourceId"`
		ResourceIDSnake *string `json:"resource_id"`
		AuthMode        *string `json:"authMode"`
		AuthModeSnake   *string `json:"auth_mode"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*c = storedVoiceCredential{Provider: raw.Provider, Model: raw.Model, Endpoint: raw.Endpoint, ResourceID: raw.ResourceID, AuthMode: raw.AuthMode}
	if c.ResourceID == nil {
		c.ResourceID = raw.ResourceIDSnake
	}
	if c.AuthMode == nil {
		c.AuthMode = raw.AuthModeSnake
	}
	return nil
}

// credentialStatus is the voice part of the status the Linux credential methods answer, read in the Tauri shell's camelCase or snake_case.
type credentialStatus struct {
	Asr     []storedVoiceCredential
	Polish  []storedVoiceCredential
	Invalid bool
}

func (s *credentialStatus) UnmarshalJSON(data []byte) error {
	var raw struct {
		VoiceAsr          []storedVoiceCredential `json:"voiceAsr"`
		VoiceAsrSnake     []storedVoiceCredential `json:"voice_asr"`
		VoicePolish       []storedVoiceCredential `json:"voicePolish"`
		VoicePolishSnake  []storedVoiceCredential `json:"voice_polish"`
		VoiceInvalid      bool                    `json:"voiceInvalid"`
		VoiceInvalidSnake bool                    `json:"voice_invalid"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*s = credentialStatus{Asr: raw.VoiceAsr, Polish: raw.VoicePolish, Invalid: raw.VoiceInvalid || raw.VoiceInvalidSnake}
	if s.Asr == nil {
		s.Asr = raw.VoiceAsrSnake
	}
	if s.Polish == nil {
		s.Polish = raw.VoicePolishSnake
	}
	return nil
}

func (s credentialStatus) stored(kind, provider string) *storedVoiceCredential {
	list := s.Asr
	if kind == "polish" {
		list = s.Polish
	}
	for i := range list {
		if list[i].Provider == provider {
			return &list[i]
		}
	}
	return nil
}

// credentials is the Linux voice credential editor's state, shared by the recognition and polish sections: the status read from the core, and per kind what the user typed, which is never filled from the file.
type credentials struct {
	p       *page
	cx      *core.Scope
	status  *core.Signal[credentialStatus]
	input   map[string]*credentialInput
	busy    *core.Signal[string]
	message map[string]*core.Signal[credentialMessage]
}

type credentialInput struct {
	token, appKey *core.Signal[string]
	// endpoint is nil until typed or chosen, so the stored endpoint shows.
	endpoint *core.Signal[*string]
}

type credentialMessage struct {
	ok   bool
	text string
}

// linuxCredentials reports whether this core edits the Linux voice credentials.
func (p *page) linuxCredentials() bool {
	return p.linux && p.has(MethodCredentialStatus) && p.has(MethodSaveVoiceCred) && p.has(MethodClearVoiceCred)
}

func (p *page) credentialsState(cx *core.Scope) *credentials {
	if p.creds != nil || !p.linuxCredentials() {
		return p.creds
	}
	c := &credentials{p: p, cx: cx, status: core.NewSignalFunc(cx, credentialStatus{}, nil), busy: core.NewSignal(cx, ""),
		input: map[string]*credentialInput{}, message: map[string]*core.Signal[credentialMessage]{}}
	for _, kind := range []string{"asr", "polish"} {
		c.input[kind] = &credentialInput{token: core.NewSignal(cx, ""), appKey: core.NewSignal(cx, ""), endpoint: core.NewSignalFunc[*string](cx, nil, nil)}
		c.message[kind] = core.NewSignal(cx, credentialMessage{})
	}
	client := p.client
	var st credentialStatus
	rust.Do(cx, func(ctx context.Context) error { return client.Call(ctx, MethodCredentialStatus, nil, &st) }, func(err error) {
		if err == nil {
			c.status.Set(st)
		}
	})
	p.creds = c
	return c
}

// linuxCredentialRows edit the voice service's credential of kind for the provider in use (VoiceCredentialSection): the state of the saved entry under its heading, Doubao's endpoint as presets or a custom address, the App Key of Doubao's legacy console and the token; saving writes only voice-provider.json and enables the voice service's socket.
func (p *page) linuxCredentialRows(cx *core.Scope, kind string) []core.Node {
	c := p.credentialsState(p.cx)
	if c == nil {
		return nil
	}
	in := c.input[kind]
	provider := func() string {
		if kind == "asr" {
			return p.provider()
		}
		return p.polishProvider()
	}
	model := func() string { return strings.TrimSpace(p.str(kind + "_model")) }
	prov := core.Untracked(cx, provider)
	doubao := kind == "asr" && prov == "doubao"
	legacy := doubao && core.Untracked(cx, p.authMode) == "legacy"
	stored := func() *storedVoiceCredential { return c.status.Get().stored(kind, provider()) }
	endpoint := func() string {
		if e := in.endpoint.Get(); e != nil {
			return *e
		}
		if s := stored(); s != nil {
			return s.Endpoint
		}
		return ""
	}
	name := locales.CredentialAsr(cx)
	if kind == "polish" {
		name = locales.CredentialPolish(cx)
	}
	status := func() string {
		s := stored()
		switch {
		case c.status.Get().Invalid:
			return locales.CredentialFileInvalid(cx)
		case s == nil:
			return locales.CredentialNotSaved(cx)
		}
		mismatch := (model() != "" && s.Model != model()) ||
			(doubao && ((strings.TrimSpace(p.str("asr_resource_id")) != "" && deref(s.ResourceID) != strings.TrimSpace(p.str("asr_resource_id"))) || deref(s.AuthMode) != p.authMode()))
		if mismatch {
			return locales.CredentialMismatch(cx)
		}
		return locales.CredentialSaved(cx)
	}
	message := c.message[kind]
	head := row.Row{Title: locales.CredentialTitle(cx, name), Help: []string{locales.CredentialHelp(cx)}, Status: status, TestID: "credential-" + kind,
		Problem: func() string {
			if m := message.Get(); !m.ok {
				return m.text
			}
			return ""
		}}
	rows := []core.Node{head}
	setEndpoint := func(v string) { in.endpoint.Set(&v) }
	customID := "credential-" + kind + "-endpoint"
	if doubao {
		cat := p.cat()
		streamEndpoint := func() string {
			if e := strings.TrimSpace(endpoint()); e != "" {
				return e
			}
			return cat.asrEndpoint("doubao")
		}
		requested := core.NewSignal(cx, false)
		custom := func() bool { return requested.Get() || cat.doubaoEndpointID(streamEndpoint()) == customEndpoint }
		var opts []ui.Option[string]
		for _, e := range cat.DoubaoStreamEndpoints {
			opts = append(opts, ui.Option[string]{Value: e.ID, Label: e.Title})
		}
		opts = append(opts, ui.Option[string]{Value: customEndpoint, Label: locales.CustomEndpoint(cx)})
		rows = append(rows, selectrow.Row[string]{Title: locales.StreamEndpoint(cx), Help: []string{locales.StreamEndpointHelpLinux(cx)}, Options: opts,
			TestID: "credential-" + kind + "-stream",
			Value: func() string {
				if custom() {
					return customEndpoint
				}
				return cat.doubaoEndpointID(streamEndpoint())
			},
			OnChange: func(v string) {
				requested.Set(v == customEndpoint)
				if e, ok := cat.doubaoEndpoint(v); ok {
					setEndpoint(e)
				}
			}},
			core.Show{When: custom, Then: func(*core.Scope) core.Node {
				return field{Title: locales.CustomEndpointAddress(cx), Help: []string{locales.CredentialDoubaoEndpointHelp(cx)}, Value: endpoint,
					Check: p.endpointCheck(true), TestID: customID,
					OnCommit: func(v string) { requested.Set(true); setEndpoint(v) }}
			}})
	} else {
		rows = append(rows, field{Title: locales.CredentialEndpoint(cx), Help: []string{locales.EndpointDefaultHelp(cx)}, Value: endpoint,
			Check: p.endpointCheck(false), OnCommit: setEndpoint, TestID: customID})
	}
	if legacy {
		rows = append(rows, field{Title: locales.DoubaoAppKey(cx), Help: []string{locales.DoubaoAppKeyHelp(cx)}, Masked: true, Value: in.appKey.Get,
			Check: p.credentialCheck(prov), OnCommit: in.appKey.Set, TestID: "credential-" + kind + "-app-key"})
	}
	tokenTitle := locales.CredentialToken(cx, name)
	if doubao && !legacy {
		tokenTitle = locales.DoubaoAPIKey(cx)
	}
	rows = append(rows, field{Title: tokenTitle, Masked: true, Value: in.token.Get, Check: p.credentialCheck(prov), OnCommit: in.token.Set,
		TestID: "credential-" + kind + "-token"})
	saveDisabled := func() bool {
		s := stored()
		return c.busy.Get() != "" || (strings.TrimSpace(in.token.Get()) == "" && s == nil) ||
			(legacy && strings.TrimSpace(in.appKey.Get()) == "" && (s == nil || deref(s.AuthMode) != "legacy"))
	}
	actions := core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
		ui.Button{Text: locales.Save(cx), Variant: ui.ButtonPrimary, Size: ui.SizeSmall, Label: locales.SaveCredential(cx, name), Disabled: saveDisabled,
			TestID: "credential-" + kind + "-save", OnPress: func() { c.save(kind, prov, doubao, legacy, endpoint) }},
		ui.Button{Text: locales.Clear(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, Label: locales.ClearCredential(cx, name),
			Disabled: func() bool { return c.busy.Get() != "" || stored() == nil }, TestID: "credential-" + kind + "-clear",
			OnPress: func() { c.clear(kind, prov) }},
	}}
	rows = append(rows, row.Row{Title: locales.CredentialActions(cx, name), TestID: "credential-" + kind + "-actions", Control: actions,
		Status: func() string {
			if m := message.Get(); m.ok {
				return m.text
			}
			return ""
		}})
	return rows
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// saveResult is what save and clear answer: the new status, and whether the user's voice service socket could be enabled.
type saveResult struct {
	Status              credentialStatus `json:"status"`
	ServiceUpdated      *bool            `json:"serviceUpdated"`
	ServiceUpdatedSnake *bool            `json:"service_updated"`
}

func (r saveResult) serviceUpdated() bool {
	if r.ServiceUpdated != nil {
		return *r.ServiceUpdated
	}
	return r.ServiceUpdatedSnake == nil || *r.ServiceUpdatedSnake
}

// save writes the credential: a blank token keeps the saved one; the App Key only for Doubao's legacy console; the resource id and authentication bind the entry to the Doubao settings above.
func (c *credentials) save(kind, provider string, doubao, legacy bool, endpoint func() string) {
	p := c.p
	cx := c.cx
	in := c.input[kind]
	token, appKey := in.token.GetUntracked(), in.appKey.GetUntracked()
	request := map[string]any{"kind": kind, "provider": provider, "endpoint": core.Untracked(cx, endpoint),
		"model": core.Untracked(cx, func() string { return p.str(kind + "_model") }), "resource_id": "", "auth_mode": ""}
	if strings.TrimSpace(token) != "" {
		request["token"] = token
	}
	if legacy && strings.TrimSpace(appKey) != "" {
		request["app_key"] = appKey
	}
	if doubao {
		request["resource_id"] = core.Untracked(cx, func() string { return p.str("asr_resource_id") })
		request["auth_mode"] = core.Untracked(cx, p.authMode)
	}
	c.run(kind, MethodSaveVoiceCred, request, func(r saveResult) credentialMessage {
		if in.token.GetUntracked() == token {
			in.token.Set("")
		}
		if in.appKey.GetUntracked() == appKey {
			in.appKey.Set("")
		}
		in.endpoint.Set(nil)
		if r.serviceUpdated() {
			return credentialMessage{ok: true, text: locales.CredentialSavedNotice(cx)}
		}
		return credentialMessage{text: locales.CredentialServiceNotUpdated(cx)}
	})
}

// clear removes the saved credential of provider.
func (c *credentials) clear(kind, provider string) {
	cx := c.cx
	c.run(kind, MethodClearVoiceCred, map[string]any{"kind": kind, "provider": provider}, func(saveResult) credentialMessage {
		return credentialMessage{ok: true, text: locales.CredentialClearedNotice(cx)}
	})
}

func (c *credentials) run(kind, method string, request map[string]any, done func(saveResult) credentialMessage) {
	if c.busy.GetUntracked() != "" {
		return
	}
	cx := c.cx
	c.busy.Set(kind)
	c.message[kind].Set(credentialMessage{})
	client := c.p.client
	var out saveResult
	rust.Do(cx, func(ctx context.Context) error { return client.Call(ctx, method, request, &out) }, func(err error) {
		c.busy.Set("")
		if err != nil {
			c.message[kind].Set(credentialMessage{text: locales.CredentialSaveFailed(cx, errorCode(err))})
			return
		}
		c.status.Set(out.Status)
		c.message[kind].Set(done(out))
	})
}
