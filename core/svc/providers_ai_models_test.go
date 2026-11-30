package svc

import (
	"context"
	"strings"
	"testing"
)

func TestProvidersAIModelsRejectsInvalidEndpointBeforeNetwork(t *testing.T) {
	raw := providersAIModels(&Request{
		Ctx:    context.Background(),
		Method: "providers.ai_models",
		Params: []byte(`{"provider":"openai","endpoint":"http://public.example.test/v1/chat/completions","token":"synthetic-token"}`),
	}, &Deps{})
	if !strings.Contains(string(raw), "ai_invalid") {
		t.Fatalf("response = %s", raw)
	}
}

func TestProvidersAIModelsWithoutNetworkDoesNotCallRustFallback(t *testing.T) {
	raw := providersAIModels(&Request{
		Ctx:    context.Background(),
		Method: "providers.ai_models",
		Params: []byte(`{"provider":"openai","endpoint":"https://example.test/v1/models","token":"synthetic-token"}`),
	}, &Deps{Rust: providersAIModelsRustMustNotRun{}})
	if string(raw) != `{"error":"ai_models_unavailable","ok":false}` {
		t.Fatalf("response = %s", raw)
	}
}

type providersAIModelsRustMustNotRun struct{}

func (providersAIModelsRustMustNotRun) Call(context.Context, string, []byte) ([]byte, error) {
	panic("Rust fallback called")
}
