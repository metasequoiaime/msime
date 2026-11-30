package voice

import (
	"context"
	"errors"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/voice/locales"
	"msime/settings-nsgo/internal/rust"
)

// providerUpdate is voice_provider_update's value: the provider, the credential box and slots after the old provider's credential went into its slot and the new one's came out, and the endpoint and model to write, absent to keep the user's, "" to clear.
type providerUpdate struct {
	Provider string            `json:"provider"`
	Token    string            `json:"token"`
	Tokens   map[string]string `json:"tokens"`
	Endpoint *string           `json:"endpoint"`
	Model    *string           `json:"model"`
}

// switcher changes a recognition or polish service the way the Rust core computes it (client-providers provider_settings::provider_update): the credential of the old service is kept in its slot and the new one's restored, and the endpoint and model are filled or cleared by the platform's field policy. While the answer is on its way the select shows the chosen service; a later choice drops an earlier answer.
type switcher struct {
	p *page
	// kind is "asr" or "polish": the service voice.<kind> and the preference prefix <kind>_.
	kind    string
	pending *core.Signal[string]
	problem *core.Signal[string]
	gen     int
}

func newSwitcher(cx *core.Scope, p *page, kind string) *switcher {
	return &switcher{p: p, kind: kind, pending: core.NewSignal(cx, ""), problem: core.NewSignal(cx, "")}
}

// fieldPolicy is how the endpoint and model follow a switch: Android's native page clears them (VoiceProviderSettings.switchProvider), and so does its NSGo page; the shared page of every other host replaces only blank or shipped values.
func (s *switcher) fieldPolicy() string {
	if s.p.android {
		return "clear"
	}
	return "fill_defaults"
}

// value is the service the select shows: the one being switched to, else the saved one.
func (s *switcher) value(saved func() string) func() string {
	return func() string {
		if v := s.pending.Get(); v != "" {
			return v
		}
		return saved()
	}
}

// change switches to provider; extra are members the same change writes besides the provider's fields (the recognition language for the system recognizer, Linux's Doubao-only fields).
func (s *switcher) change(provider string, extra func() map[string]any) {
	p := s.p
	cx := p.cx
	pre := s.kind + "_"
	current := core.Untracked(cx, func() map[string]any {
		return map[string]any{
			"provider": p.str(pre + "provider"),
			"endpoint": p.str(pre + "endpoint"),
			"model":    p.str(pre + "model"),
			"token":    p.str(pre + "token"),
			"tokens":   p.tokens(pre + "tokens"),
		}
	})
	if current["provider"] == provider {
		return
	}
	s.gen++
	gen := s.gen
	s.pending.Set(provider)
	s.problem.Set("")
	if !p.has(MethodProviderUpdate) {
		s.pending.Set("")
		s.problem.Set(locales.SwitchFailed(cx, rust.CodeUnknownMethod))
		return
	}
	request := map[string]any{"service": "voice." + s.kind, "provider": provider, "current": current, "field_policy": s.fieldPolicy()}
	client := p.client
	rust.Do(cx, func(ctx context.Context) error {
		var out providerUpdate
		err := client.Call(ctx, MethodProviderUpdate, request, &out)
		cx.Post(func() {
			if gen != s.gen {
				return
			}
			s.pending.Set("")
			if err == nil && out.Provider != provider {
				err = errors.New(locales.For(cx).SwitchMismatch())
			}
			if err != nil {
				s.problem.Set(locales.SwitchFailed(cx, err.Error()))
				return
			}
			patch := map[string]any{pre + "provider": out.Provider, pre + "token": out.Token, pre + "tokens": out.tokenMap()}
			if out.Endpoint != nil {
				patch[pre+"endpoint"] = *out.Endpoint
			}
			if out.Model != nil {
				patch[pre+"model"] = *out.Model
			}
			if extra != nil {
				for k, v := range core.Untracked(cx, extra) {
					patch[k] = v
				}
			}
			p.set(patch)
		})
		return nil
	}, nil)
}

// tokenMap is the slots as preferences members.
func (u providerUpdate) tokenMap() map[string]any {
	out := make(map[string]any, len(u.Tokens))
	for k, v := range u.Tokens {
		out[k] = v
	}
	return out
}

// asrExtra are the members a recognition switch to provider writes besides the provider's own (VoiceInputBasicsSection): the system recognizer takes a locale, so an automatic language becomes zh-CN; Linux's voice service reads the Doubao resource and hotword table ids only for Doubao, so a switch clears them.
func (p *page) asrExtra(provider string) func() map[string]any {
	return func() map[string]any {
		extra := map[string]any{}
		if provider == "system" && p.str("language") == "auto" {
			extra["language"] = "zh-CN"
		}
		if p.linux {
			extra["asr_resource_id"] = ""
			extra["doubao_boosting_table_id"] = ""
		}
		return extra
	}
}
