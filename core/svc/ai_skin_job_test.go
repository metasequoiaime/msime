package svc

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/wire"
	"uuid"
)

func TestAiSkinJobWithoutNetworkValidatesInGo(t *testing.T) {
	fallback := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	aiSkinJobRegister(c, &Deps{Rust: fallback, SessionStoreEngine: fallback})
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

func TestAiSkinJobInvalidDirectoryDoesNotUseRust(t *testing.T) {
	fallback := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	aiSkinJobRegister(c, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	raw, err := c.Call(context.Background(), "ai_skin_job", []byte(`{"directory":"relative","action":{"operation":"get","id":"synthetic"}}`))
	if err != nil || string(raw) != `{"error":"ai_skin_invalid","ok":false}` || fallback.called("ai_skin_job") {
		t.Fatalf("response=%s err=%v fallback=%v", raw, err, fallback.called("ai_skin_job"))
	}
}

func TestAiSkinJobSessionStoreUsesGoHTTP(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/skins/jobs/"+strings.Repeat("a", 48) {
			t.Fatalf("unexpected job request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"id":"`+strings.Repeat("a", 48)+`","state":"running"}`)
	})
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	store := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	if err := store.Save(account.SavedSession{
		SessionID:       &id,
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    900,
			User:         account.User{ID: "synthetic-user"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	aiSkinJobRegister(c, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	raw, err := c.Call(context.Background(), "ai_skin_job", []byte(`{"session_store":7,"action":{"operation":"get","id":"`+strings.Repeat("a", 48)+`"}}`))
	if err != nil || !strings.Contains(string(raw), `"state":"running"`) || !rust.called("session_store") || rust.called("account_access_token") {
		t.Fatalf("response=%s err=%v calls=%v", raw, err, rust.calls)
	}
}

func TestAiSkinJobSessionStoreNeedsGoNetwork(t *testing.T) {
	fallback := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	aiSkinJobRegister(c, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	raw, err := c.Call(context.Background(), "ai_skin_job", []byte(`{"session_store":7,"action":{"operation":"get","id":"`+strings.Repeat("a", 48)+`"}}`))
	if err != nil || string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called("ai_skin_job") {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called("ai_skin_job"))
	}
}
