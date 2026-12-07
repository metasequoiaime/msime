package svc

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/netx"
	"msime/core/wire"
)

func TestAccountAccessTokenUsesSavedLoginBeforeAnonymous(t *testing.T) {
	directory := t.TempDir()
	network := netx.NewService(netx.Options{})
	defer network.Close()
	accountStore := account.NewFileSessionStorage(directory, account.NativeLayout)
	if err := accountStore.Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900,
		User: account.User{ID: "synthetic-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	accountAccessTokenRegister(c, &Deps{Network: network})
	raw, err := c.Call(context.Background(), "account_access_token", []byte(`{"directory":"`+directory+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"ok":true,"value":{"access_token":"`+strings.Repeat("a", 64)+`","user_id":"synthetic-user","anonymous":false}}` {
		t.Fatalf("got %s", raw)
	}
}

func TestEnsureAnonymousAccountUsesAnExistingSessionWithoutNetwork(t *testing.T) {
	directory := t.TempDir()
	store := account.NewAnonymousSessionStorage(directory)
	if err := store.Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("c", 64), RefreshToken: strings.Repeat("d", 64), TokenType: "Bearer", ExpiresIn: 900,
		User: account.User{ID: "anonymous-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	network := netx.NewService(netx.Options{})
	defer network.Close()
	c := wire.New(wire.Options{})
	defer c.Close()
	accountAccessTokenRegister(c, &Deps{Network: network})
	raw, err := c.Call(context.Background(), "ensure_anonymous_account", []byte(`"`+directory+`"`))
	if err != nil || string(raw) != `{"ok":true,"value":true}` {
		t.Fatalf("got %s, err=%v", raw, err)
	}
}

func TestAccountEnsureAnonymousWithoutNetworkUsesExistingSession(t *testing.T) {
	directory := t.TempDir()
	if err := account.NewAnonymousSessionStorage(directory).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("c", 64), RefreshToken: strings.Repeat("d", 64), TokenType: "Bearer", ExpiresIn: 900,
			User: account.User{ID: "anonymous-user"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","action":{"operation":"ensure_anonymous"}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":true}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountEnsureAnonymousWithoutNetworkWithoutSessionReturnsUnavailable(t *testing.T) {
	directory := t.TempDir()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","action":{"operation":"ensure_anonymous"}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountAccessTokenRejectsMobileStoreAndMissingDirectory(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	c := wire.New(wire.Options{})
	defer c.Close()
	accountAccessTokenRegister(c, &Deps{Network: network})
	for _, params := range []string{`{}`, `{"directory":"relative"}`, `{"directory":"/synthetic","session_store":7}`} {
		raw, err := c.Call(context.Background(), "account_access_token", []byte(params))
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != `{"error":"account_invalid","ok":false}` {
			t.Fatalf("params %s: got %s", params, raw)
		}
	}
}

func TestAccountAccessTokenUsesHostSessionStoreInGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected account request: %s %s", r.Method, r.URL.Path)
	})
	defer network.Close()
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	storage := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	if err := storage.Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900,
		User: account.User{ID: "synthetic-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	raw := accountAccessToken(&Request{Ctx: context.Background(), Method: "account_access_token", Params: []byte(`{"session_store":7}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	expected := `{"ok":true,"value":{"access_token":"` + strings.Repeat("a", 64) + `","user_id":"synthetic-user","anonymous":false}}`
	if string(raw) != expected || !rust.called("session_store") || rust.called("account_access_token") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountLegacyEnsureAnonymousLeavesSignedInSessionInLegacyDirectory(t *testing.T) {
	directory, legacy := t.TempDir(), t.TempDir()
	saved := account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
		User: account.User{ID: "synthetic-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}
	legacyStore := account.NewFileSessionStorage(legacy, account.NativeLayout)
	if err := legacyStore.Save(saved); err != nil {
		t.Fatal(err)
	}
	saved.Tokens.User.ID = "anonymous-user"
	if err := account.NewAnonymousSessionStorage(directory).Save(saved); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request with an existing anonymous session: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: fmt.Appendf(nil, `{"directory":%q,"legacy_directory":%q,"action":{"operation":"ensure_anonymous"}}`, directory, legacy),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || string(raw) != `{"ok":true,"value":true}` {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if old, err := legacyStore.Load(); err != nil || old == nil || old.Tokens.User.ID != "synthetic-user" {
		t.Fatalf("signed-in session moved during anonymous registration: %v", err)
	}
	if current, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil || current != nil {
		t.Fatalf("unexpected signed-in session at current directory: %v", err)
	}
}

func TestAccountLegacyEnsureAnonymousWithoutNetworkUsesGoAnonymousBoundary(t *testing.T) {
	directory, legacy := t.TempDir(), t.TempDir()
	legacyStore := account.NewFileSessionStorage(legacy, account.NativeLayout)
	if err := legacyStore.Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
		User: account.User{ID: "synthetic-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	if err := account.NewAnonymousSessionStorage(directory).Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("e", 64), RefreshToken: strings.Repeat("f", 64), TokenType: "Bearer", ExpiresIn: 3600,
		User: account.User{ID: "anonymous-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: fmt.Appendf(nil, `{"directory":%q,"legacy_directory":%q,"action":{"operation":"ensure_anonymous"}}`, directory, legacy),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":true}` || fallback.called {
		t.Fatalf("response=%s rust=%v", raw, fallback.called)
	}
	if old, err := legacyStore.Load(); err != nil || old == nil {
		t.Fatalf("legacy signed-in session changed: %v", err)
	}
	if current, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil || current != nil {
		t.Fatalf("unexpected current signed-in session: %#v err=%v", current, err)
	}

	fallback = &accountRustRecorder{}
	raw = accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: fmt.Appendf(nil, `{"directory":%q,"legacy_directory":%q,"action":{"operation":"ensure_anonymous","extra":true}}`, t.TempDir(), t.TempDir()),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s rust=%v", raw, fallback.called)
	}
}
