package svc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"msime/core/netx"
	"msime/core/providers/ai"
)

func TestFetchAIModelsUsesBearerAndParsesResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer synthetic-token" {
			t.Fatalf("request path=%s auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"alpha"},{"id":"beta"}]}`))
	}))
	defer server.Close()
	network := netx.NewService(netx.Options{SystemProxy: func() (string, string, string) { return "", "", "" }})
	defer network.Close()
	models, err := fetchAIModels(context.Background(), network, server.URL+"/v1/models", "synthetic-token")
	if err != nil || len(models) != 2 || models[0] != "alpha" {
		t.Fatalf("models=%v err=%v", models, err)
	}
	_ = ai.ModelsMaxCount
}

func TestAIModelsWithoutNetworkDoesNotCallRustFallback(t *testing.T) {
	fallback := &aiModelsRustMustNotRun{}
	raw := aiModels(&Request{
		Ctx:    context.Background(),
		Method: "ai_models",
		Params: []byte(`{"endpoint":"https://example.test/v1/models","token":"synthetic-token"}`),
	}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"ai_models_unavailable","ok":false}` {
		t.Fatalf("response = %s", raw)
	}
}

type aiModelsRustMustNotRun struct{}

func (*aiModelsRustMustNotRun) Call(context.Context, string, []byte) ([]byte, error) {
	panic("Rust fallback called")
}
