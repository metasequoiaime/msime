package voice

import (
	"context"

	"msime/settings-nsgo/internal/pages/voice/locales"
)

// The draft checks of the page's text fields, by the same rules the preferences store applies when it saves (client-providers' provider_settings and client-core's model setting checks), so a value it would refuse is caught at the field. Without the method on this core a draft is saved as typed and the save reports a refusal.

// endpointCheck checks a service address: https, or wss for Doubao's streaming endpoint; empty uses the service's default.
func (p *page) endpointCheck(websocket bool) func(ctx context.Context, text string) (string, error) {
	msg := locales.For(p.cx).EndpointInvalid()
	return func(ctx context.Context, text string) (string, error) {
		if !p.has(MethodEndpointIssue) {
			return "", nil
		}
		var out struct {
			Accepted bool    `json:"accepted"`
			Issue    *string `json:"issue"`
		}
		if err := p.client.Call(ctx, MethodEndpointIssue, map[string]any{"endpoint": text, "websocket": websocket}, &out); err != nil {
			return "", err
		}
		if out.Accepted {
			return "", nil
		}
		if out.Issue != nil && *out.Issue != "" {
			return *out.Issue, nil
		}
		return msg, nil
	}
}

// credentialCheck checks a credential for provider: empty deletes it; otherwise no control characters, at most 16 KiB, and ASCII for Doubao's handshake. The rows are rebuilt when the provider changes, so the provider is the one shown.
func (p *page) credentialCheck(provider string) func(ctx context.Context, text string) (string, error) {
	msg := locales.For(p.cx).CredentialInvalid()
	return func(ctx context.Context, text string) (string, error) {
		if !p.has(MethodCredentialIssue) {
			return "", nil
		}
		var out struct {
			Accepted bool `json:"accepted"`
		}
		if err := p.client.Call(ctx, MethodCredentialIssue, map[string]any{"provider": provider, "value": text}, &out); err != nil {
			return "", err
		}
		if out.Accepted {
			return "", nil
		}
		return msg, nil
	}
}

// modelSettingCheck checks asr_model_mirror or asr_model_path as Preferences::validate does.
func (p *page) modelSettingCheck(key, problem string) func(ctx context.Context, text string) (string, error) {
	return func(ctx context.Context, text string) (string, error) {
		if !p.has(MethodModelSettingCheck) {
			return "", nil
		}
		var out map[string]bool
		if err := p.client.Call(ctx, MethodModelSettingCheck, map[string]any{key: text}, &out); err != nil {
			return "", err
		}
		if ok, present := out[key]; present && !ok {
			return problem, nil
		}
		return "", nil
	}
}
