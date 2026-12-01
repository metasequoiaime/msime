package svc

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"msime/core/wire"
)

func TestAiSkinJobWithoutNetworkValidatesInGo(t *testing.T) {
	fallback := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	aiSkinJobRegister(c, &Deps{Rust: fallback})
	for _, action := range []string{
		`{"operation":"create","prompt":"synthetic"}`,
		`{"operation":"get","id":"bad"}`,
		`{"operation":"delete","id":"bad"}`,
	} {
		raw, err := c.Call(context.Background(), "ai_skin_job", []byte(`{"directory":"/synthetic","action":`+action+`}`))
		if err != nil || string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called("ai_skin_job") {
			t.Fatalf("action=%s response=%s err=%v rust=%v", action, raw, err, fallback.called("ai_skin_job"))
		}
	}
}

func TestAiSkinJobSessionStoreUsesGoHTTP(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/skins/jobs/"+strings.Repeat("a", 48) {
			t.Fatalf("unexpected job request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"id":"`+strings.Repeat("a", 48)+`","state":"running"}`)
	})
	rust := &communityStoreRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	aiSkinJobRegister(c, &Deps{Network: network, Rust: rust})
	raw, err := c.Call(context.Background(), "ai_skin_job", []byte(`{"session_store":7,"action":{"operation":"get","id":"`+strings.Repeat("a", 48)+`"}}`))
	if err != nil || !strings.Contains(string(raw), `"state":"running"`) || !rust.called("account_access_token") {
		t.Fatalf("response=%s err=%v calls=%v", raw, err, rust.calls)
	}
}

func TestAiSkinJobSessionStoreNeedsGoNetwork(t *testing.T) {
	fallback := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	aiSkinJobRegister(c, &Deps{Rust: fallback})
	raw, err := c.Call(context.Background(), "ai_skin_job", []byte(`{"session_store":7,"action":{"operation":"get","id":"`+strings.Repeat("a", 48)+`"}}`))
	if err != nil || string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called("ai_skin_job") {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called("ai_skin_job"))
	}
}
