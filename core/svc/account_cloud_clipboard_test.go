package svc

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/netx"
	"msime/core/wire"
	"strings"
	"uuid"
)

func TestAccountCloudClipboardRejectsInvalidActionBeforeFallback(t *testing.T) {
	for _, params := range []string{
		`{}`,
		`{"directory":"/synthetic","session_store":7,"action":{"operation":"list"}}`,
		`{"directory":"relative","action":{"operation":"list"}}`,
		`{"directory":"/synthetic","action":{"operation":"delete","id":"bad"}}`,
		`{"directory":"/synthetic","action":{"operation":"set_retention","days":2}}`,
		`{"directory":"/synthetic","action":{"operation":"add"}}`,
	} {
		raw := accountCloudClipboard(&Request{Ctx: context.Background(), Method: "account_cloud_clipboard", Params: []byte(params)}, &Deps{})
		if string(raw) != `{"error":"account_invalid","ok":false}` {
			t.Fatalf("params=%s response=%s", params, raw)
		}
	}
}

func TestAccountCloudClipboardNonDirectSessionStoreNeedsNetworkForGo(t *testing.T) {
	raw := accountCloudClipboard(&Request{
		Ctx:    context.Background(),
		Method: "account_cloud_clipboard",
		Params: []byte(`{"session_store":7,"action":{"operation":"list","search":""}}`),
	}, &Deps{Rust: &communityStoreRustFake{}})
	if string(raw) != `{"error":"account_unavailable","ok":false}` {
		t.Fatalf("response=%s", raw)
	}
}

func TestAccountCloudClipboardDirectSessionStoreUsesGoHTTP(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/v1/users/me/clipboard/settings" {
			t.Fatalf("unexpected clipboard request: %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	store := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	if err := store.Save(account.SavedSession{SessionID: &id, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()), Tokens: account.Tokens{AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "synthetic-user"}}}); err != nil {
		t.Fatal(err)
	}
	raw := accountCloudClipboard(&Request{Ctx: context.Background(), Method: "account_cloud_clipboard", Params: []byte(`{"session_store":7,"action":{"operation":"set_enabled","enabled":false}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"enabled":false}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account_cloud_clipboard") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountCloudClipboardDirectActionDoesNotRequireEngineOrRust(t *testing.T) {
	fallback := wire.New(wire.Options{})
	defer fallback.Close()
	method := wire.Method{Name: "account_cloud_clipboard", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}
	called := false
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		called = true
		return map[string]string{"owner": "rust"}, nil
	})
	network := netx.NewService(netx.Options{SystemProxy: func() (string, string, string) { return "", "", "" }})
	defer network.Close()
	raw := accountCloudClipboard(&Request{
		Ctx:    context.Background(),
		Method: "account_cloud_clipboard",
		Params: []byte(`{"directory":"/synthetic","action":{"operation":"clear"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unauthorized","ok":false}` {
		t.Fatalf("response=%s", raw)
	}
	if called {
		t.Fatal("account_cloud_clipboard called Rust for a direct account action")
	}
	raw = accountCloudClipboard(&Request{
		Ctx:    context.Background(),
		Method: "account_cloud_clipboard",
		Params: []byte(`{"directory":"/synthetic","action":{"operation":"list","search":""}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"engine_unavailable","ok":false}` {
		t.Fatalf("E2E action response=%s", raw)
	}
	if called {
		t.Fatal("account_cloud_clipboard called Rust for a missing E2E engine")
	}
}

func TestAccountCloudClipboardWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountCloudClipboard(&Request{
		Ctx:    context.Background(),
		Method: "account_cloud_clipboard",
		Params: []byte(`{"directory":"/synthetic","action":{"operation":"clear"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}
