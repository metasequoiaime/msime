package providers

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/ai/providers/locales"
	"msime/settings-nsgo/internal/rust"
)

// AICredential is a stored AI credential as the Linux status reports it: the provider and what it is bound to, never the token.
type AICredential struct {
	Provider string `json:"provider"`
	Endpoint string `json:"endpoint"`
	Model    string `json:"model"`
}

// TencentCredential is the stored Tencent Cloud credential's region; the secrets are never reported.
type TencentCredential struct {
	Region string `json:"region"`
}

// LinuxStatus is linux.provider_credentials_status' value (ProviderCredentialStatus).
type LinuxStatus struct {
	AI []AICredential `json:"ai"`
	// AIInvalid is an AI file the provider would refuse, so no AI provider works until it is saved again or removed.
	AIInvalid      bool               `json:"aiInvalid"`
	Tencent        *TencentCredential `json:"tencent"`
	TencentInvalid bool               `json:"tencentInvalid"`
}

// Message is the line a save or a removal leaves under its buttons.
type Message struct {
	OK   bool
	Text string
}

// The credentials a page saves and clears.
const (
	KindAI      = "ai"
	KindTencent = "tencent"
)

// Linux reads and writes the Linux provider credential files for one page. It runs on the graph goroutine; the calls go through rust.Do. One save or removal runs at a time, as use-provider-credentials.tsx allows.
type Linux struct {
	cx       *core.Scope
	client   *rust.Client
	status   *core.Signal[*LinuxStatus]
	busy     *core.Signal[string]
	messages *core.Signal[map[string]Message]
	// saved counts successful writes, so a page can tell its draft was taken.
	saved *core.Signal[int]
}

// NewLinux reads the status; nil where the core has no Linux credential files (every platform but Linux).
func NewLinux(cx *core.Scope) *Linux {
	client := rust.Use(cx)
	if client == nil || !client.Has(MethodLinuxStatus) {
		return nil
	}
	l := &Linux{cx: cx, client: client, status: core.NewSignalFunc[*LinuxStatus](cx, nil, nil), busy: core.NewSignal(cx, ""),
		messages: core.NewSignalFunc(cx, map[string]Message{}, nil), saved: core.NewSignal(cx, 0)}
	var status LinuxStatus
	rust.Do(cx, func(ctx context.Context) error {
		return client.Call(ctx, MethodLinuxStatus, nil, &status)
	}, func(err error) {
		if err == nil {
			l.status.Set(&status)
		}
	})
	return l
}

// Status is the last status read, tracked; nil until the first read answers (or when it failed).
func (l *Linux) Status() *LinuxStatus { return l.status.Get() }

// AI is the stored credential of provider, tracked.
func (l *Linux) AI(provider string) (AICredential, bool) {
	if s := l.status.Get(); s != nil {
		for _, c := range s.AI {
			if c.Provider == provider {
				return c, true
			}
		}
	}
	return AICredential{}, false
}

// Busy reports whether a save or removal of kind runs, tracked.
func (l *Linux) Busy(kind string) bool { return l.busy.Get() == kind }

// Running reports whether any save or removal runs, tracked.
func (l *Linux) Running() bool { return l.busy.Get() != "" }

// Message is the line of kind's last save or removal, tracked.
func (l *Linux) Message(kind string) Message { return l.messages.Get()[kind] }

// Saved counts the writes that succeeded, tracked.
func (l *Linux) Saved() int { return l.saved.Get() }

func (l *Linux) setMessage(kind string, m Message) {
	next := map[string]Message{}
	for k, v := range l.messages.GetUntracked() {
		next[k] = v
	}
	next[kind] = m
	l.messages.Set(next)
}

// Run calls method with params for kind (KindAI, KindTencent) and takes the status it answers; success is the line shown after it worked, and done runs on the graph goroutine after a success. A call while another runs does nothing.
func (l *Linux) Run(kind, method string, params any, success string, done func()) {
	if l.busy.GetUntracked() != "" {
		return
	}
	l.busy.Set(kind)
	l.setMessage(kind, Message{})
	var status LinuxStatus
	rust.Do(l.cx, func(ctx context.Context) error {
		return l.client.Call(ctx, method, params, &status)
	}, func(err error) {
		l.busy.Set("")
		if err != nil {
			l.setMessage(kind, Message{Text: CredentialMessage(l.cx, Code(err))})
			return
		}
		l.status.Set(&status)
		l.saved.Set(l.saved.GetUntracked() + 1)
		l.setMessage(kind, Message{OK: true, Text: success})
		if done != nil {
			done()
		}
	})
}

// SavedMessage is the line after a credential was saved.
func SavedMessage(cx *core.Scope) string { return locales.CredentialSaved(cx) }

// ClearedMessage is the line after a credential was removed.
func ClearedMessage(cx *core.Scope) string { return locales.CredentialCleared(cx) }

// CredentialMessage is the line for a credential file error code (providerCredentialErrorMessage).
func CredentialMessage(cx *core.Scope, code string) string {
	switch code {
	case "provider_credentials_invalid_endpoint":
		return locales.ErrorInvalidEndpoint(cx)
	case "provider_credentials_invalid_model":
		return locales.ErrorInvalidModel(cx)
	case "provider_credentials_invalid_provider":
		return locales.ErrorInvalidProvider(cx)
	case "provider_credentials_invalid_token", "provider_credentials_invalid_secret":
		return locales.ErrorInvalidSecret(cx)
	case "provider_credentials_token_required":
		return locales.ErrorTokenRequired(cx)
	case "provider_credentials_invalid_region":
		return locales.ErrorInvalidRegion(cx)
	case "provider_credentials_too_many_profiles":
		return locales.ErrorTooManyProfiles(cx)
	case "provider_credentials_existing_invalid":
		return locales.ErrorExisting(cx)
	case "provider_credentials_location":
		return locales.ErrorLocation(cx)
	}
	return locales.ErrorStorage(cx)
}

// Actions is the 保存凭据 and 清除凭据 row of a Linux credential with the line its last save or removal left, as credential-actions.tsx draws it. 清除凭据 shows while a credential is stored.
type Actions struct {
	Linux        *Linux
	Kind         string
	SaveDisabled func() bool
	Stored       func() bool
	OnSave       func()
	OnClear      func()
	TestID       string
}

func (a Actions) id(part string) string {
	if a.TestID == "" {
		return ""
	}
	return a.TestID + "-" + part
}

// Render implements core.Node.
func (a Actions) Render(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	buttons := core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
		ui.Button{Text: locales.SaveCredential(cx), Variant: ui.ButtonPrimary, Size: ui.SizeSmall, TestID: a.id("save"),
			Disabled: func() bool { return a.Linux.Running() || (a.SaveDisabled != nil && a.SaveDisabled()) }, OnPress: a.OnSave},
		core.Show{When: a.Stored, Then: func(cx *core.Scope) core.Node {
			return ui.Button{Text: locales.ClearCredential(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: a.id("clear"),
				Disabled: a.Linux.Running, OnPress: a.OnClear}
		}},
	}}
	message := core.Show{When: func() bool { return a.Linux.Message(a.Kind).Text != "" }, Then: func(*core.Scope) core.Node {
		t := ui.Textf(func() string { return a.Linux.Message(a.Kind).Text }, 11.5, ui.Regular, func() core.Color {
			if a.Linux.Message(a.Kind).OK {
				return colors.Muted()
			}
			return colors.Danger()
		})
		t.TestID = a.id("message")
		return t
	}}
	return core.View{TestID: a.TestID, Style: core.Style{Gap: 6, Padding: core.Symmetric(6, 12)}, Children: []core.Node{buttons, message}}
}
