package svc

import (
	"context"
	"fmt"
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

func TestVoiceDeleteUsesAnonymousSessionAndReauthenticates(t *testing.T) {
	t.Run("current directory", func(t *testing.T) {
		testVoiceDeleteReauthentication(t, t.TempDir(), "")
	})
	t.Run("legacy directory", func(t *testing.T) {
		directory, legacy := t.TempDir(), t.TempDir()
		if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
			Tokens: account.Tokens{
				AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
				User: account.User{ID: "synthetic-user"},
			},
			ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
		}); err != nil {
			t.Fatal(err)
		}
		testVoiceDeleteReauthentication(t, directory, legacy)
		if saved, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil || saved == nil || saved.Tokens.User.ID != "synthetic-user" {
			t.Fatalf("adopted session = %#v, err=%v", saved, err)
		}
	})
}

func testVoiceDeleteReauthentication(t *testing.T, directory, legacy string) {
	t.Helper()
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
	voiceDeleteCalls := 0
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/users/me/data":
			body, _ := io.ReadAll(r.Body)
			if string(body) != `{"sections":["voice"]}` {
				t.Errorf("unexpected voice delete body: %q", body)
			}
			voiceDeleteCalls++
			if voiceDeleteCalls == 1 {
				if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("e", 64) {
					t.Errorf("unexpected stale anonymous token: %q", r.Header.Get("Authorization"))
				}
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, `{"error":{"code":"recent_login_required"}}`)
				return
			}
			if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("c", 64) {
				t.Errorf("unexpected refreshed anonymous token: %q", r.Header.Get("Authorization"))
			}
			w.WriteHeader(http.StatusNoContent)
		case "/v1/auth/challenges":
			_, _ = io.WriteString(w, `{"challenge_id":"anonymous-challenge","expires_in":300}`)
		case "/v1/auth/login":
			_, _ = io.WriteString(w, `{"access_token":"`+strings.Repeat("c", 64)+`","refresh_token":"`+strings.Repeat("d", 64)+`","token_type":"Bearer","expires_in":3600,"user":{"id":"anonymous-user","display_name":"Anonymous User","created_at":"2026-01-01T00:00:00Z"}}`)
		default:
			t.Errorf("unexpected voice delete request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	params := fmt.Appendf(nil, `{"directory":%q,"action":{"operation":"voice_delete"}`, directory)
	if legacy != "" {
		params = fmt.Appendf(params, `,"legacy_directory":%q`, legacy)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: append(params, '}'),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || string(raw) != `{"ok":true,"value":null}` || voiceDeleteCalls != 2 {
		t.Fatalf("response=%s, voice=%d, rust=%v", raw, voiceDeleteCalls, fallback.called)
	}
	if saved, err := account.NewAnonymousSessionStorage(directory).Load(); err != nil || saved == nil || saved.Tokens.AccessToken != strings.Repeat("c", 64) {
		t.Fatalf("anonymous session = %#v, err=%v", saved, err)
	}
}

func TestVoiceDeleteWithoutAnonymousIdentityDoesNotUseRust(t *testing.T) {
	directory := t.TempDir()
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"voice_delete"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestVoiceDeleteWithoutNetworkAndIdentityDoesNotCallRust(t *testing.T) {
	directory := t.TempDir()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"voice_delete"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":null}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestVoiceDeleteWithoutNetworkWithIdentityReturnsUnavailable(t *testing.T) {
	directory := t.TempDir()
	if _, err := account.AnonymousIdentityInDirectory(directory).Ensure(); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"voice_delete"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestVoiceDeleteLegacyDirectoryWithoutNetworkUsesGoIdentityBoundary(t *testing.T) {
	directory, legacy := t.TempDir(), t.TempDir()
	if _, err := account.AnonymousIdentityInDirectory(directory).Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"voice_delete"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s rust=%v", raw, fallback.called)
	}
	if saved, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil || saved == nil || saved.Tokens.User.ID != "synthetic-user" {
		t.Fatalf("adopted session = %#v, err=%v", saved, err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}

	fallback = &accountRustRecorder{}
	raw = accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","legacy_directory":"` + t.TempDir() + `","action":{"operation":"voice_delete","extra":true}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s rust=%v", raw, fallback.called)
	}
}

func TestVoiceDeleteSessionStoreUsesGoAndReauthenticates(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/users/me/data":
			if r.Method != http.MethodDelete {
				t.Errorf("unexpected voice delete method: %s", r.Method)
			}
			if r.Header.Get("Authorization") == "Bearer "+strings.Repeat("e", 64) {
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, `{"error":{"code":"recent_login_required"}}`)
				return
			}
			if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("c", 64) {
				t.Errorf("unexpected refreshed token: %q", r.Header.Get("Authorization"))
			}
			w.WriteHeader(http.StatusNoContent)
		case "/v1/auth/challenges":
			_, _ = io.WriteString(w, `{"challenge_id":"anonymous-challenge","expires_in":300}`)
		case "/v1/auth/login":
			_, _ = io.WriteString(w, `{"access_token":"`+strings.Repeat("c", 64)+`","refresh_token":"`+strings.Repeat("d", 64)+`","token_type":"Bearer","expires_in":3600,"user":{"id":"anonymous-user","display_name":"Anonymous User","created_at":"2026-01-01T00:00:00Z"}}`)
		default:
			t.Errorf("unexpected voice delete request: %s %s", r.Method, r.URL.Path)
		}
	})
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := account.AnonymousIdentityInStore(backend).Ensure(); err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	anonymousStore := account.NewHostSessionStorage(backend, account.AnonymousSlot, locks)
	if err := anonymousStore.Save(account.SavedSession{SessionID: &id, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()), Tokens: account.Tokens{AccessToken: strings.Repeat("e", 64), RefreshToken: strings.Repeat("f", 64), TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "anonymous-user"}}}); err != nil {
		t.Fatal(err)
	}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"voice_delete"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":null}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
	if saved, err := anonymousStore.Load(); err != nil || saved == nil || saved.Tokens.AccessToken != strings.Repeat("c", 64) {
		t.Fatalf("anonymous session = %#v, err=%v", saved, err)
	}
}
