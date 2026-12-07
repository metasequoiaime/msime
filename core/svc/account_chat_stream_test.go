package svc

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"uuid"
)

func TestAccountChatStreamRejectsInvalidRequestBeforeNetwork(t *testing.T) {
	for _, params := range []string{
		`{}`,
		`{"directory":"relative","request_id":"synthetic","messages":[],"model":"fixture"}`,
		`{"directory":"/synthetic","request_id":"bad id","messages":[],"model":"fixture"}`,
	} {
		raw := accountChatStream(&Request{Ctx: context.Background(), Method: "account_chat_stream", Params: []byte(params)}, &Deps{})
		if !strings.Contains(string(raw), "account_invalid") {
			t.Fatalf("params=%s response=%s", params, raw)
		}
	}
}

func TestAccountChatCancelCancelsRegisteredGoStream(t *testing.T) {
	const id = "svc-test-account-chat-cancel"
	ctx, finish, err := accountChatStreamRequests.Begin(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer finish()
	raw := accountChatCancel(&Request{
		Ctx:    context.Background(),
		Method: "account_chat_cancel",
		Params: []byte(`{"request_id":"` + id + `"}`),
	})
	if string(raw) != `{"ok":true,"value":true}` {
		t.Fatalf("response = %s", raw)
	}
	if ctx.Err() == nil {
		t.Fatal("registered stream context was not cancelled")
	}
}

func TestAccountChatStreamWithoutNetworkDoesNotCallRustFallback(t *testing.T) {
	for _, params := range []string{
		`{"directory":"/synthetic","request_id":"synthetic-chat","messages":[],"model":"fixture"}`,
		`{"directory":"/synthetic","legacy_directory":"/legacy","request_id":"synthetic-chat-legacy","messages":[],"model":"fixture"}`,
	} {
		raw := accountChatStream(&Request{
			Ctx:    context.Background(),
			Method: "account_chat_stream",
			Params: []byte(params),
		}, &Deps{Rust: accountChatStreamRustMustNotRun{}})
		if string(raw) != `{"error":"account_unavailable","ok":false}` {
			t.Fatalf("params=%s response = %s", params, raw)
		}
	}
}

func TestAccountChatStreamSessionStoreUsesGoSSE(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected chat request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"合成"}}]}

data: [DONE]

`)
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
	raw := accountChatStream(&Request{Ctx: context.Background(), Method: "account_chat_stream", Params: []byte(`{"session_store":7,"request_id":"synthetic-stream","messages":[{"role":"user","content":"合成"}],"model":"synthetic-model"}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"合成"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account_chat_stream") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountChatStreamAdoptsLegacyDirectoryBeforeNetworkCheck(t *testing.T) {
	legacy := t.TempDir()
	directory := t.TempDir()
	expires := uint64(time.Now().Add(time.Hour).UnixMilli())
	saved := account.SavedSession{
		Tokens: account.Tokens{
			AccessToken:  "synthetic-access-token",
			RefreshToken: "synthetic-refresh-token",
			TokenType:    "Bearer",
			ExpiresIn:    3600,
			User:         account.User{ID: "synthetic-user"},
		},
		ExpiresAtUnixMS: expires,
	}
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(saved); err != nil {
		t.Fatal(err)
	}
	raw := accountChatStream(&Request{
		Ctx:    context.Background(),
		Method: "account_chat_stream",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","request_id":"synthetic-chat-legacy-move","messages":[],"model":"fixture"}`),
	}, &Deps{Rust: accountChatStreamRustMustNotRun{}})
	if string(raw) != `{"error":"account_unavailable","ok":false}` {
		t.Fatalf("response = %s", raw)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

type accountChatStreamRustMustNotRun struct{}

func (accountChatStreamRustMustNotRun) Call(context.Context, string, []byte) ([]byte, error) {
	panic("Rust fallback called")
}
