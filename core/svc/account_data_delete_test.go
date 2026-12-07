package svc

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"uuid"
)

func TestAccountDataDeleteSessionStoreUsesGoWithoutVoice(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/v1/users/me/data" {
			t.Errorf("unexpected data delete request: %s %s", r.Method, r.URL.RequestURI())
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"data_delete","sections":["preferences"]}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":null}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountDataDeleteSessionStoreUsesGoAndCleansAnonymousVoiceSamples(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/v1/users/me/data" {
			t.Errorf("unexpected data delete request: %s %s", r.Method, r.URL.RequestURI())
		}
		if r.Header.Get("Authorization") == "Bearer "+strings.Repeat("a", 64) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("e", 64) {
			t.Errorf("unexpected data delete token: %q", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusNoContent)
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
	anonymousStore := account.NewHostSessionStorage(backend, account.AnonymousSlot, locks)
	if err := anonymousStore.Save(account.SavedSession{SessionID: &id, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()), Tokens: account.Tokens{AccessToken: strings.Repeat("e", 64), RefreshToken: strings.Repeat("f", 64), TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "anonymous-user"}}}); err != nil {
		t.Fatal(err)
	}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"data_delete","sections":["voice"]}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"voice_samples":{"ok":true}}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountDataDeleteUsesGoAndCleansAnonymousVoiceSamples(t *testing.T) {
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
	accountDeleteCalls, voiceDeleteCalls := 0, 0
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/users/me/data" {
			t.Errorf("unexpected data delete request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		body, _ := io.ReadAll(r.Body)
		switch r.Header.Get("Authorization") {
		case "Bearer " + strings.Repeat("a", 64):
			accountDeleteCalls++
			if string(body) != `{"sections":["preferences","voice"]}` {
				t.Errorf("unexpected account data delete body: %q", body)
			}
			w.WriteHeader(http.StatusNoContent)
		case "Bearer " + strings.Repeat("e", 64):
			voiceDeleteCalls++
			if string(body) != `{"sections":["voice"]}` {
				t.Errorf("unexpected voice data delete body: %q", body)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected data delete token: %q", r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"data_delete","sections":["preferences","voice"]}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || string(raw) != `{"ok":true,"value":{"voice_samples":{"ok":true}}}` || accountDeleteCalls != 1 || voiceDeleteCalls != 1 {
		t.Fatalf("response=%s, account=%d, voice=%d, rust=%v", raw, accountDeleteCalls, voiceDeleteCalls, fallback.called)
	}
}

func TestAccountDataDeleteWithoutVoiceDoesNotUseAnonymousSession(t *testing.T) {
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
	requests := 0
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) || string(body) != `{"sections":["phrases"]}` {
			t.Errorf("unexpected data delete request: %s %q %q", r.URL.Path, r.Header.Get("Authorization"), body)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"data_delete","sections":["phrases"]}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || string(raw) != `{"ok":true,"value":null}` || requests != 1 {
		t.Fatalf("response=%s, requests=%d, rust=%v", raw, requests, fallback.called)
	}
}

func TestAccountDataDeleteWithoutNetworkDoesNotUseRust(t *testing.T) {
	directory := t.TempDir()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"data_delete","sections":["phrases"]}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || string(raw) != `{"error":"account_unavailable","ok":false}` {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountDataDeleteWithoutNetworkRejectsInvalidActionBeforeRust(t *testing.T) {
	directory := t.TempDir()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"data_delete","sections":[]}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || string(raw) != `{"error":"account_invalid","ok":false}` {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}
