package svc

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/base/sjson"
	"uuid"
)

func TestAccountPreferencesPutBindsOwnerAndRevision(t *testing.T) {
	directory := t.TempDir()
	seedPluginInstallAccount(t, directory)
	var calls atomic.Int32
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		index := calls.Add(1)
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != `{"revision":7,"settings":{"input.enabled":true}}` ||
			r.Method != http.MethodPut || r.URL.Path != "/v1/users/me/preferences" ||
			r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected preference replacement: %s %s %q, err=%v", r.Method, r.URL.Path, body, err)
		}
		if index == 2 {
			w.WriteHeader(http.StatusConflict)
			return
		}
		_, _ = io.WriteString(w, `{"revision":8,"settings":{"input.enabled":true}}`)
	})
	for _, tc := range []struct {
		user  string
		want  []byte
		calls int32
	}{
		{"another-user", Err("account_cancelled", nil), 0},
		{"synthetic-user", []byte(`{"ok":true,"value":{"revision":8,"settings":{"input.enabled":true}}}`), 1},
		{"synthetic-user", Err("account_conflict", nil), 2},
	} {
		params, err := sjson.Marshal(map[string]any{
			"directory": directory,
			"action": map[string]any{
				"operation": "preferences_put", "user_id": tc.user, "revision": 7,
				"document": map[string]bool{"input.enabled": true},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		fallback := &accountRustRecorder{}
		response := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params},
			&Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
		if fallback.called || !bytes.Equal(response, tc.want) || calls.Load() != tc.calls {
			t.Fatalf("response=%s, want=%s, requests=%d, rust=%v", response, tc.want, calls.Load(), fallback.called)
		}
	}
}

func TestAccountPreferencesPutSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPut || r.URL.Path != "/v1/users/me/preferences" || string(body) != `{"revision":7,"settings":{"input.enabled":true}}` {
			t.Errorf("unexpected session store preference: %s %s %q", r.Method, r.URL.Path, body)
		}
		_, _ = io.WriteString(w, `{"revision":8,"settings":{"input.enabled":true}}`)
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"preferences_put","user_id":"synthetic-user","revision":7,"document":{"input.enabled":true}}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"revision":8,"settings":{"input.enabled":true}}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}
