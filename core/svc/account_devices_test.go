package svc

import (
	"context"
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

func TestAccountDevicesSessionStoreListUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me/sessions" {
			t.Errorf("unexpected device request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = w.Write([]byte(`{"sessions":[]}`))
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"sessions_list"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"sessions":[]}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountDeviceRevokeSessionStoreUsesGoForOtherDevice(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/users/me/sessions":
			_, _ = w.Write([]byte(`{"sessions":[{"id":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","platform":"macos","name":"合成设备","app_version":"0.1.0","created_at":"2026-01-01T00:00:00Z","last_active":"2026-01-01T00:00:00Z","current":false}]}`))
		case "DELETE /v1/users/me/sessions/cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected revoke request: %s %s", r.Method, r.URL.RequestURI())
		}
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"session_revoke","id":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"signed_out":false}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountDeviceRevokeCurrentSessionStoreUsesGoToSignOut(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me/sessions" {
			t.Errorf("unexpected device request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = w.Write([]byte(`{"sessions":[{"id":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","platform":"macos","name":"合成设备","app_version":"0.1.0","created_at":"2026-01-01T00:00:00Z","last_active":"2026-01-01T00:00:00Z","current":true}]}`))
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"session_revoke","id":"` + strings.Repeat("c", 64) + `"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"signed_out":true}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountDevicesRejectInvalidRequestsBeforeRust(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	fallback := &accountRustRecorder{}
	for _, action := range []string{
		`{"operation":"sessions_list","extra":true}`,
		`{"operation":"session_revoke","id":"short"}`,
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
		t.Fatal("invalid device request reached Rust")
	}
}

func TestAccountDevicesRequireSignedInAccount(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"sessions_list"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unauthorized","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountDevicesWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"sessions_list"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountDevicesWithoutNetworkStillRejectsInvalidAction(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"session_revoke","id":"short"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountDeviceRevokeSessionStoreWithoutNetworkDoesNotUseRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"session_store":7,"action":{"operation":"session_revoke","id":"` + strings.Repeat("c", 64) + `"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountLegacyDevicesUseGoAfterAdoption(t *testing.T) {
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
		switch {
		case r.Method == "GET" && r.URL.Path == "/v1/users/me/sessions":
			_, _ = w.Write([]byte(`{"sessions":[{"id":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","platform":"macos","name":"合成设备","app_version":"0.1.0","created_at":"2026-01-01T00:00:00Z","last_active":"2026-01-01T00:00:00Z","current":false}]}`))
		case r.Method == "DELETE" && strings.HasSuffix(r.URL.Path, strings.Repeat("c", 64)):
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
	defer network.Close()
	fallback := &accountRustRecorder{}
	base := `{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":`
	list := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(base + `{"operation":"sessions_list"}}`)}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !strings.Contains(string(list), `"id":"cccccccc`) {
		t.Fatalf("legacy list = %s, rust=%v", list, fallback.called)
	}
	revoke := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","action":{"operation":"session_revoke","id":"` + strings.Repeat("c", 64) + `"}}`)}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || string(revoke) != `{"ok":true,"value":{"signed_out":false}}` {
		t.Fatalf("revoke = %s, rust=%v", revoke, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}
