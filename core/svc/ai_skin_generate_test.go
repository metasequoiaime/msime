package svc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAiSkinGenerateValidatesInGoBeforeNetwork(t *testing.T) {
	fallback := &remainingRustFake{}
	for _, params := range []string{
		`{"directory":"/synthetic","request_id":"synthetic","prompt":""}`,
		`{"directory":"relative","request_id":"synthetic","prompt":"合成描述"}`,
		`{"directory":"/synthetic","request_id":"bad id","prompt":"合成描述"}`,
		`{"directory":"/synthetic","session_store":7,"request_id":"synthetic","prompt":"合成描述"}`,
	} {
		raw := aiSkinGenerate(&Request{Ctx: context.Background(), Method: "ai_skin_generate", Params: []byte(params)}, &Deps{Rust: fallback})
		if string(raw) != `{"error":"ai_skin_invalid","ok":false}` {
			t.Fatalf("params=%s response=%s", params, raw)
		}
	}
	if fallback.called("ai_skin_generate") {
		t.Fatal("invalid request reached the Rust fallback")
	}
}

func TestAiSkinGenerateSessionStoreNeedsNetworkForGoPipeline(t *testing.T) {
	fallback := &remainingRustFake{}
	raw := aiSkinGenerate(&Request{Ctx: context.Background(), Method: "ai_skin_generate", Params: []byte(`{"session_store":7,"request_id":"synthetic","prompt":"合成描述"}`)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called("ai_skin_generate") {
		t.Fatalf("response=%s rust=%v", raw, fallback.called("ai_skin_generate"))
	}
}

func TestAiSkinCancelCancelsRegisteredGoGeneration(t *testing.T) {
	const id = "svc-test-ai-skin-cancel"
	ctx, finish, err := aiSkinRequests.Begin(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer finish()
	raw := aiSkinCancel(&Request{Ctx: context.Background(), Method: "ai_skin_cancel", Params: []byte(`{"request_id":"` + id + `"}`)})
	if string(raw) != `{"ok":true,"value":true}` || ctx.Err() == nil {
		t.Fatalf("response=%s cancelled=%v", raw, ctx.Err())
	}
}

func TestAiSkinGenerateRunsDirectoryPipelineInGo(t *testing.T) {
	directory := t.TempDir()
	seedPluginInstallAccount(t, directory)
	var created atomic.Int32
	artwork := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nsynthetic"))
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"synthetic-model"}],"default_model":"synthetic-model"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/chat/completions":
			body, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": aiSkinTestPlans()}}}})
			_, _ = w.Write(body)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/skins/jobs":
			id := strings.Repeat("a", 47) + string(rune('1'+created.Add(1)))
			_, _ = io.WriteString(w, `{"id":"`+id+`","state":"running"}`)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/skins/jobs/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/skins/jobs/")
			_, _ = io.WriteString(w, `{"id":"`+id+`","state":"succeeded","artwork":{"b64_json":"`+artwork+`","mime_type":"image/png","width":512,"height":512}}`)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/skins/jobs/"):
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Fatalf("unexpected AI skin request: %s %s", r.Method, r.URL.Path)
		}
	})
	fallback := &remainingRustFake{}
	raw := aiSkinGenerate(&Request{Ctx: context.Background(), Method: "ai_skin_generate", Params: []byte(`{"directory":"` + directory + `","request_id":"synthetic-generate","prompt":"合成的竹林设计"}`)}, &Deps{Network: network, Rust: fallback})
	if !strings.Contains(string(raw), `"ok":true`) || strings.Count(string(raw), `"artwork"`) != 3 || fallback.called("ai_skin_generate") {
		t.Fatalf("response=%s rust=%v", raw, fallback.called("ai_skin_generate"))
	}
}

func TestAiSkinGenerateUsesRustOnlyForSessionToken(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"synthetic-model"}],"default_model":"synthetic-model"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/chat/completions":
			_, _ = io.WriteString(w, `{"choices":[]}`)
		default:
			t.Fatalf("unexpected session-store AI skin request: %s %s", r.Method, r.URL.Path)
		}
	})
	fallback := &aiSkinTokenRustFake{}
	raw := aiSkinGenerate(&Request{Ctx: context.Background(), Method: "ai_skin_generate", Params: []byte(`{"session_store":7,"request_id":"synthetic-store","prompt":"合成描述"}`)}, &Deps{Network: network, Rust: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || !fallback.called("account_access_token") || fallback.called("ai_skin_generate") {
		t.Fatalf("response=%s calls=%v", raw, fallback.calls)
	}
}

type aiSkinTokenRustFake struct{ calls []string }

func (f *aiSkinTokenRustFake) Call(_ context.Context, method string, _ []byte) ([]byte, error) {
	f.calls = append(f.calls, method)
	if method != "account_access_token" {
		return nil, errors.New("unexpected Rust method")
	}
	return []byte(`{"ok":true,"value":{"access_token":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","user_id":"synthetic-user","anonymous":false}}`), nil
}

func (f *aiSkinTokenRustFake) called(method string) bool {
	for _, value := range f.calls {
		if value == method {
			return true
		}
	}
	return false
}

func aiSkinTestPlans() string {
	makeDesign := func(shape, material, accent, prompt string) string {
		return `{"name":"晨雾","description":"竹林里的薄雾","artworkPrompt":"` + prompt + `","background":"#E8F0EB","keyBackground":"#FFFFFF","keyForeground":"#17251D","accent":"` + accent + `","actionBackground":"` + accent + `","gradientEnd":null,"gradientHorizontal":false,"keyShape":"` + shape + `","keyMaterial":"` + material + `","cornerRadius":8,"borderWidth":0,"shadow":0.1,"pattern":0,"monospaced":false}`
	}
	prompt := func(s string) string {
		return "远山薄雾中的竹林与流水，主体靠近画面边缘，中央留白远山薄雾中的竹林与流水，主体靠近画面边缘，中央留白" + s
	}
	return `{"skins":[` + makeDesign("pebble", "raised", "#185C47", prompt("甲")) + `,` + makeDesign("capsule", "glass", "#1C3F6E", prompt("乙")) + `,` + makeDesign("ticket", "paper", "#6E2C1C", prompt("丙")) + `]}`
}
