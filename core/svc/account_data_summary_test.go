package svc

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"uuid"
)

func TestAccountDataSummarySessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me/data" {
			t.Errorf("unexpected data summary request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"bytes":12,"sections":[{"id":"settings","bytes":12,"items":1}]}`)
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"data_summary"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !json.Valid(raw) || strings.Contains(string(raw), `"error"`) || !strings.Contains(string(raw), `"anonymous_voice":"none"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountDataSummarySessionStoreMergesAnonymousVoice(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me/data" {
			t.Errorf("unexpected data summary request: %s %s", r.Method, r.URL.RequestURI())
		}
		switch r.Header.Get("Authorization") {
		case "Bearer " + strings.Repeat("a", 64):
			_, _ = io.WriteString(w, `{"bytes":12,"sections":[{"id":"phrases","bytes":12,"items":1}]}`)
		case "Bearer " + strings.Repeat("e", 64):
			_, _ = io.WriteString(w, `{"bytes":300,"sections":[{"id":"voice","bytes":300,"items":2}]}`)
		default:
			t.Errorf("unexpected summary token: %q", r.Header.Get("Authorization"))
		}
	})
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	accountStore := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	if err := accountStore.Save(account.SavedSession{SessionID: &id, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()), Tokens: account.Tokens{AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "synthetic-user"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := account.AnonymousIdentityInStore(backend).Ensure(); err != nil {
		t.Fatal(err)
	}
	anonymousStore := account.NewHostSessionStorage(backend, account.AnonymousSlot, locks)
	if err := anonymousStore.Save(account.SavedSession{SessionID: &id, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()), Tokens: account.Tokens{AccessToken: strings.Repeat("e", 64), RefreshToken: strings.Repeat("f", 64), TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "anonymous-user"}}}); err != nil {
		t.Fatal(err)
	}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"data_summary"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"anonymous_voice":"included","bytes":312,"sections":[{"id":"phrases","bytes":12,"items":1},{"id":"voice","bytes":300,"items":2}]}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountDataSummaryMergesAnonymousVoice(t *testing.T) {
	directory := t.TempDir()
	if err := account.NewFileSessionStorage(directory, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "signed-in-user", DisplayName: "Synthetic User", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := account.AnonymousIdentityInDirectory(directory).Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := account.NewAnonymousSessionStorage(directory).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("e", 64), RefreshToken: strings.Repeat("f", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "anonymous-user", DisplayName: "Anonymous User", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	requests := 0
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me/data" {
			t.Errorf("unexpected summary request: %s %s", r.Method, r.URL.Path)
		}
		if body, _ := io.ReadAll(r.Body); len(body) != 0 {
			t.Errorf("summary request has body: %q", body)
		}
		switch r.Header.Get("Authorization") {
		case "Bearer " + strings.Repeat("a", 64):
			_, _ = io.WriteString(w, `{"bytes":12,"sections":[{"id":"phrases","bytes":12,"items":1}]}`)
		case "Bearer " + strings.Repeat("e", 64):
			_, _ = io.WriteString(w, `{"bytes":300,"sections":[{"id":"voice","bytes":300,"items":2}]}`)
		default:
			t.Errorf("unexpected summary token: %q", r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"data_summary"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || string(raw) != `{"ok":true,"value":{"anonymous_voice":"included","bytes":312,"sections":[{"id":"phrases","bytes":12,"items":1},{"id":"voice","bytes":300,"items":2}]}}` || requests != 2 {
		t.Fatalf("response=%s, requests=%d, rust=%v", raw, requests, fallback.called)
	}
}

func TestAccountDataSummaryWithoutAnonymousIdentityDoesNotUseRust(t *testing.T) {
	directory := t.TempDir()
	if err := account.NewFileSessionStorage(directory, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "signed-in-user", DisplayName: "Synthetic User", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected summary token: %q", r.Header.Get("Authorization"))
		}
		_, _ = io.WriteString(w, `{"bytes":12,"sections":[{"id":"phrases","bytes":12,"items":1}]}`)
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"data_summary"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || string(raw) != `{"ok":true,"value":{"anonymous_voice":"none","bytes":12,"sections":[{"id":"phrases","bytes":12,"items":1}]}}` {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountDataSummaryWithoutNetworkDoesNotUseRust(t *testing.T) {
	directory := t.TempDir()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"data_summary"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || string(raw) != `{"error":"account_unavailable","ok":false}` {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountDataSummaryWithoutNetworkRejectsInvalidActionBeforeRust(t *testing.T) {
	directory := t.TempDir()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"data_summary","extra":true}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || string(raw) != `{"error":"account_invalid","ok":false}` {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}
