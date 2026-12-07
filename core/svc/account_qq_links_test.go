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
	"msime/core/netx"
	"uuid"
)

func TestAccountQqLinksSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/users/me/qq-links":
			_, _ = io.WriteString(w, `{"links":[{"id":"12","created_at":"2026-01-01T00:00:00Z"}]}`)
		case "POST /v1/users/me/qq-links":
			_, _ = io.WriteString(w, `{"id":"13","created_at":"2026-01-01T00:00:00Z"}`)
		case "DELETE /v1/users/me/qq-links/12":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected QQ request: %s %s", r.Method, r.URL.RequestURI())
		}
	})
	for _, action := range []string{`{"operation":"qq_links"}`, `{"operation":"qq_link_redeem","code":"12-34 5678"}`, `{"operation":"qq_link_delete","id":"12"}`} {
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
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":` + action + `}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
		if strings.Contains(string(raw), `"error"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
			t.Fatalf("action=%s response=%s calls=%v", action, raw, rust.calls)
		}
	}
}

func TestAccountQqLinksRejectInvalidRequestsBeforeRust(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	fallback := &accountRustRecorder{}
	for _, action := range []string{
		`{"operation":"qq_link_redeem","code":"1234"}`,
		`{"operation":"qq_link_delete","id":"01"}`,
		`{"operation":"qq_links","extra":true}`,
	} {
		raw := accountRequestCall(&Request{
			Ctx:    context.Background(),
			Method: "account",
			Params: []byte(`{"directory":"` + t.TempDir() + `","action":` + action + `}`),
		}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_invalid","ok":false}` {
			t.Fatalf("action=%s response=%s", action, raw)
		}
	}
	if fallback.called {
		t.Fatal("invalid QQ link request reached Rust")
	}
}

func TestAccountQqLinksRequiresSignedInAccount(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"qq_links"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unauthorized","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountQqLinksWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"qq_links"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountQqLinksWithoutNetworkStillRejectsInvalidAction(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"qq_link_redeem","code":"1234"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountLegacyQqLinksUseGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/v1/users/me/qq-links" {
			_, _ = w.Write([]byte(`{"links":[{"id":"12","created_at":"2026-01-01T00:00:00Z"}]}`))
			return
		}
		http.NotFound(w, r)
	})
	defer network.Close()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"qq_links"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !strings.Contains(string(raw), `"id":"12"`) {
		t.Fatalf("legacy QQ links = %s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}
