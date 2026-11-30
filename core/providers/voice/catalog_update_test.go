package voice

import "testing"

func TestProviderUpdateForPreservesTokensAndOfflineFields(t *testing.T) {
	current := ProviderFields{Provider: "openai", Endpoint: "https://api.openai.com/v1/audio/transcriptions", Model: "whisper-1", Token: "synthetic-openai", Tokens: map[string]string{"local": "synthetic-unused"}}
	got, ok := ProviderUpdateFor(ProviderServiceASR, "local", current, "")
	if !ok || got.Provider != "local" || got.Token != "" || got.Endpoint == nil || *got.Endpoint != "" || got.Model == nil || *got.Model != "" || got.Tokens["openai"] != "synthetic-openai" {
		t.Fatalf("patch = %+v, ok=%v", got, ok)
	}
	clear, ok := ProviderUpdateFor(ProviderServicePolish, "deepseek", ProviderFields{Provider: "groq", Token: "synthetic-current", Tokens: map[string]string{"deepseek": "synthetic-target"}}, ProviderFieldClear)
	if !ok || clear.Endpoint == nil || *clear.Endpoint != "" || clear.Model == nil || *clear.Model != "" || clear.Token != "synthetic-target" || clear.Tokens["groq"] != "synthetic-current" {
		t.Fatalf("clear patch = %+v, ok=%v", clear, ok)
	}
}
