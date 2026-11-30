package svc

import (
	"context"
	"strings"
	"testing"
)

func TestProvidersAITestRejectsInvalidEndpointBeforeNetwork(t *testing.T) {
	raw := providersAITest(&Request{
		Ctx:    context.Background(),
		Method: "providers.ai_test",
		Params: []byte(`{"provider":"openai","endpoint":"http://public.example.test/v1/chat/completions","model":"m","prompt":"","text":"x","token":"synthetic-token"}`),
	}, &Deps{})
	if !strings.Contains(string(raw), "ai_invalid") {
		t.Fatalf("response = %s", raw)
	}
}

func TestProvidersAITestWithoutNetworkDoesNotCallRustFallback(t *testing.T) {
	raw := providersAITest(&Request{
		Ctx:    context.Background(),
		Method: "providers.ai_test",
		Params: []byte(`{"provider":"openai","endpoint":"https://example.test/v1/chat/completions","model":"model-a","prompt":"prompt","text":"text","token":"synthetic-token"}`),
	}, &Deps{Rust: providersAITestRustMustNotRun{}})
	if string(raw) != `{"error":"ai_test_unavailable","ok":false}` {
		t.Fatalf("response = %s", raw)
	}
}

type providersAITestRustMustNotRun struct{}

func (providersAITestRustMustNotRun) Call(context.Context, string, []byte) ([]byte, error) {
	panic("Rust fallback called")
}
