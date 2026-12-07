package svc

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/netx"
	"uuid"
)

func TestAccountPhrasesSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/users/me/phrases" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected phrase request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"revision":3,"phrases":[]}`)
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"phrases_load"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"revision":3,"phrases":[]}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountPhrasesRejectInvalidSaveBeforeRust(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"phrases_save","revision":-1,"phrases":[]}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	raw = accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"phrases_save","revision":0}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("missing phrases response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountPhrasesRequireSignedInAccount(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	fallback := &accountRustRecorder{}
	for _, action := range []string{
		`{"operation":"phrases_load"}`,
		`{"operation":"phrases_save","revision":0,"phrases":[]}`,
	} {
		raw := accountRequestCall(&Request{
			Ctx:    context.Background(),
			Method: "account",
			Params: []byte(`{"directory":"` + t.TempDir() + `","action":` + action + `}`),
		}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_unauthorized","ok":false}` {
			t.Fatalf("action=%s response=%s", action, raw)
		}
	}
	if fallback.called {
		t.Fatal("phrases request reached Rust")
	}
}

func TestAccountPhrasesWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"phrases_load"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountPhrasesWithoutNetworkStillRejectsInvalidAction(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"phrases_save","revision":-1,"phrases":[]}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountLegacyPhrasesWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	legacy, directory := t.TempDir(), t.TempDir()
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"phrases_load"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountLegacyPhrasesUseGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	network := netx.NewService(netx.Options{})
	defer network.Close()
	fallback := &accountRustRecorder{}
	for _, action := range []string{
		`{"operation":"phrases_load"}`,
		`{"operation":"phrases_save","revision":0,"phrases":[]}`,
	} {
		raw := accountRequestCall(&Request{
			Ctx:    context.Background(),
			Method: "account",
			Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":` + action + `}`),
		}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_unauthorized","ok":false}` || fallback.called {
			t.Fatalf("action=%s response=%s, rust=%v", action, raw, fallback.called)
		}
	}
}
