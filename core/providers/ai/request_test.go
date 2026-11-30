package ai

import (
	"encoding/json"
	"testing"

	"msime/core/prefs"
)

func TestBuildHTTPDescriptorUsesOriginScopedCredentialAndJSONUserPayload(t *testing.T) {
	config := prefs.AiAssistantPreferences{
		Enabled: true, Provider: "openai", Model: "synthetic-model", Endpoint: "https://api.openai.com/v1/chat/completions", CandidateLimit: 3,
		Tokens: map[string]string{"https://api.openai.com:443": "synthetic-token"},
	}
	value, failure := BuildHTTPDescriptor(config, SuggestionRequest{SegmentedPinyin: []string{"ni", "hao"}, Context: "合成上下文", CandidateLimit: 3})
	if failure != "" {
		t.Fatalf("failure = %q", failure)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var descriptor map[string]any
	if err := json.Unmarshal(raw, &descriptor); err != nil {
		t.Fatal(err)
	}
	if descriptor["timeout_ms"] != float64(8000) || descriptor["connect_timeout_ms"] != float64(2500) {
		t.Fatalf("descriptor timeouts = %#v", descriptor)
	}
	headers := descriptor["headers"].(map[string]any)
	if headers["Authorization"] != "Bearer synthetic-token" {
		t.Fatalf("headers = %#v", headers)
	}
	body := descriptor["body"].(map[string]any)
	messages := body["messages"].([]any)
	user := messages[1].(map[string]any)["content"].(string)
	var payload map[string]any
	if err := json.Unmarshal([]byte(user), &payload); err != nil {
		t.Fatal(err)
	}
	if user != `{"segmented_pinyin":["ni","hao"],"context":"合成上下文","candidate_limit":3,"output_format":"json"}` {
		t.Fatalf("user payload bytes = %s", user)
	}
	if payload["output_format"] != "json" || payload["candidate_limit"] != float64(3) || payload["mode"] != nil {
		t.Fatalf("user payload = %#v", payload)
	}
}

func TestBuildHTTPDescriptorKeepsProviderCredentialAndThinkingRules(t *testing.T) {
	config := prefs.AiAssistantPreferences{
		Enabled: true, Provider: "deepseek", Model: "deepseek-chat", Endpoint: "https://api.deepseek.com/chat/completions", CandidateLimit: 3, Thinking: "high",
		Token: "synthetic-deepseek-token",
	}
	value, failure := BuildHTTPDescriptor(config, SuggestionRequest{Mode: "english", Input: "synthetic", Context: "", CandidateLimit: 3})
	if failure != "" {
		t.Fatalf("failure = %q", failure)
	}
	raw, _ := json.Marshal(value)
	var descriptor map[string]any
	_ = json.Unmarshal(raw, &descriptor)
	if descriptor["timeout_ms"] != float64(30000) {
		t.Fatalf("timeout = %#v", descriptor["timeout_ms"])
	}
	body := descriptor["body"].(map[string]any)
	if body["max_tokens"] != float64(8192) || body["reasoning_effort"] != "high" {
		t.Fatalf("thinking body = %#v", body)
	}
	ollama := config
	ollama.Provider, ollama.Endpoint, ollama.Token = "ollama", "http://localhost:11434/v1/chat/completions", ""
	ollama.Model = "synthetic"
	if _, failure := BuildHTTPDescriptor(ollama, SuggestionRequest{SegmentedPinyin: []string{"ni"}, CandidateLimit: 3}); failure != "" {
		t.Fatalf("ollama failure = %q", failure)
	}
}

func TestBuildHTTPDescriptorRejectsInvalidRequestAndMissingCredential(t *testing.T) {
	config := prefs.AiAssistantPreferences{Enabled: true, Provider: "openai", Model: "synthetic", Endpoint: "https://api.openai.com/v1/chat/completions", CandidateLimit: 3}
	if _, failure := BuildHTTPDescriptor(config, SuggestionRequest{SegmentedPinyin: []string{"ni"}, CandidateLimit: 3}); failure != "AI provider request configuration is invalid" {
		t.Fatalf("missing credential failure = %q", failure)
	}
	config.Tokens = map[string]string{"https://api.openai.com:443": "synthetic-token"}
	if _, failure := BuildHTTPDescriptor(config, SuggestionRequest{CandidateLimit: 3}); failure != "segmented pinyin is empty or too large" {
		t.Fatalf("invalid request failure = %q", failure)
	}
	config.Enabled = false
	value, failure := BuildHTTPDescriptor(config, SuggestionRequest{})
	if value != nil || failure != "" {
		t.Fatalf("disabled result = %#v/%q", value, failure)
	}
}

func TestBuildTranslationHTTPDescriptorUsesFixedPromptAndProviderThinkingRule(t *testing.T) {
	config := prefs.AiAssistantPreferences{
		Enabled: true, Provider: "deepseek", Model: "deepseek-chat", Endpoint: "https://api.deepseek.com/chat/completions", CandidateLimit: 3,
		Token: "synthetic-deepseek-token",
	}
	value, failure := BuildTranslationHTTPDescriptor(config, TranslationRequest{Text: "合成文本", SourceLanguage: "zh", TargetLanguage: "en"})
	if failure != "" {
		t.Fatalf("failure = %q", failure)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var descriptor map[string]any
	if err := json.Unmarshal(raw, &descriptor); err != nil {
		t.Fatal(err)
	}
	body := descriptor["body"].(map[string]any)
	if body["temperature"] != float64(0) {
		t.Fatalf("temperature = %#v", body["temperature"])
	}
	if body["thinking"].(map[string]any)["type"] != "disabled" {
		t.Fatalf("thinking = %#v", body["thinking"])
	}
	messages := body["messages"].([]any)
	if messages[0].(map[string]any)["content"] != DefaultTranslationPrompt {
		t.Fatal("translation prompt changed")
	}
	if _, failure := BuildTranslationHTTPDescriptor(config, TranslationRequest{Text: "", SourceLanguage: "zh", TargetLanguage: "en"}); failure != "candidate text is empty or too large" {
		t.Fatalf("invalid text failure = %q", failure)
	}
}
