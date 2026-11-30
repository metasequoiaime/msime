package ai

import "testing"

func TestProviderUpdateKeepsCustomSlotsAndDefaults(t *testing.T) {
	current := AiProviderFields{Enabled: true, Provider: "deepseek", Endpoint: "https://alpha.example/v1/chat/completions", Model: "synthetic-alpha", Endpoints: map[string]string{"openai": "https://beta.example/v1/chat/completions"}, Models: map[string]string{"openai": "synthetic-beta"}}
	got, ok := ProviderUpdate("openai", current)
	if !ok || got.Endpoint != "https://beta.example/v1/chat/completions" || got.Model != "synthetic-beta" || got.Endpoints["deepseek"] != current.Endpoint || got.Models["deepseek"] != current.Model || !got.Enabled {
		t.Fatalf("openai = %+v, ok=%v", got, ok)
	}
	back, ok := ProviderUpdate("deepseek", got)
	if !ok || back.Endpoint != current.Endpoint || back.Model != current.Model || !back.Enabled {
		t.Fatalf("deepseek = %+v, ok=%v", back, ok)
	}
}

func TestProviderUpdateRejectsUnknownAndInvalidFields(t *testing.T) {
	current := AiProviderFields{Provider: "deepseek", Endpoint: "", Model: ""}
	if _, ok := ProviderUpdate("unknown", current); ok {
		t.Fatal("unknown provider accepted")
	}
	current.Model = "x\n"
	if _, ok := ProviderUpdate("openai", current); ok {
		t.Fatal("invalid model accepted")
	}
}
