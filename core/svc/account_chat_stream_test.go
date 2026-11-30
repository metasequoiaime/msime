package svc

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/account"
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
	}, &Deps{})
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
