package svc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"msime/core/netx"
)

func TestFetchAITestSendsBodyAndBearer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer synthetic-token" || r.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("method=%s auth=%q content=%q", r.Method, r.Header.Get("Authorization"), r.Header.Get("Content-Type"))
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["model"] != "model-a" {
			t.Fatalf("body=%v err=%v", body, err)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"  synthetic reply "}}]}`))
	}))
	defer server.Close()
	network := netx.NewService(netx.Options{SystemProxy: func() (string, string, string) { return "", "", "" }})
	defer network.Close()
	reply, err := fetchAITest(context.Background(), network, aiTestRequest{Endpoint: server.URL, Model: "model-a", Prompt: "prompt", Token: "synthetic-token", Text: "text"})
	if err != nil || reply != "synthetic reply" {
		t.Fatalf("reply=%q err=%v", reply, err)
	}
}

func TestAITestRejectsUnsafeRequestBeforeNetwork(t *testing.T) {
	for _, request := range []string{
		`{"endpoint":"http://public.example.test/v1/chat/completions","model":"m","prompt":"","token":"t","text":"x"}`,
		`{"endpoint":"https://example.test/v1/chat/completions","model":"m","prompt":"","token":"bad\n-token","text":"x"}`,
	} {
		raw := aiTest(&Request{Ctx: context.Background(), Method: "ai_test", Params: []byte(request)}, &Deps{})
		if !strings.Contains(string(raw), "ai_invalid") {
			t.Fatalf("request=%s response=%s", request, raw)
		}
	}
}

func TestAITestWithoutNetworkDoesNotCallRustFallback(t *testing.T) {
	params := []byte(`{"endpoint":"https://example.test/v1/chat/completions","model":"model-a","prompt":"prompt","token":"synthetic-token","text":"text"}`)
	raw := aiTest(&Request{Ctx: context.Background(), Method: "ai_test", Params: params}, &Deps{Rust: aiTestRustMustNotRun{}})
	if string(raw) != `{"error":"ai_test_unavailable","ok":false}` {
		t.Fatalf("response = %s", raw)
	}
}

type aiTestRustMustNotRun struct{}

func (aiTestRustMustNotRun) Call(context.Context, string, []byte) ([]byte, error) {
	type impossible struct{}
	panic(impossible{})
}
