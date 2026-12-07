package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/base/sjson"
	"uuid"
)

func TestAccountDiagnosticsSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me/diagnostics" {
			t.Errorf("unexpected diagnostics request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"accesses":[],"snapshot":null}`)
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"diagnostics_state","user_id":"synthetic-user"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !json.Valid(raw) || strings.Contains(string(raw), `"error"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountDiagnosticsManagementStaysWithSnapshotOwner(t *testing.T) {
	directory := t.TempDir()
	seedPluginInstallAccount(t, directory)
	oldToken, refreshToken := strings.Repeat("e", 64), strings.Repeat("f", 64)
	newToken := strings.Repeat("c", 64)
	const owner = "synthetic-anonymous"
	if err := account.NewAnonymousSessionStorage(directory).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: oldToken, RefreshToken: refreshToken, TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: owner, DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	const state = `{"accesses":[{"arguments":{"limit":18446744073709551615},"at":"2026-01-01T00:00:00Z","bytes":0,"result_count":0,"tool":"synthetic_tool"}],"snapshot":null}`
	var calls atomic.Int32
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		request := r.Method + " " + r.URL.Path
		auth := r.Header.Get("Authorization")
		switch step := calls.Add(1); step {
		case 1:
			if request != "GET /v1/users/me/diagnostics" || auth != "Bearer "+oldToken {
				t.Error("unexpected diagnostics state request")
			}
			_, _ = io.WriteString(w, state)
		case 2, 4:
			want := oldToken
			if step == 4 {
				want = newToken
			}
			if request != "POST /v1/users/me/diagnostics/token" || auth != "Bearer "+want {
				t.Error("unexpected diagnostics token request")
			}
			if step == 2 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = io.WriteString(w, `{"token":"msk_synthetic"}`)
		case 3:
			body, err := io.ReadAll(r.Body)
			if request != "POST /v1/auth/refresh" || auth != "" || err != nil || string(body) != `{"refresh_token":"`+refreshToken+`"}` {
				t.Error("unexpected synthetic session refresh")
			}
			_, _ = io.WriteString(w, `{"access_token":"`+newToken+`","refresh_token":"`+refreshToken+`","token_type":"Bearer","expires_in":3600,"user":{"id":"`+owner+`","display_name":"合成用户","created_at":"2026-01-01T00:00:00Z"}}`)
		case 5:
			if request != "DELETE /v1/users/me/diagnostics" || auth != "Bearer "+newToken {
				t.Error("unexpected diagnostics deletion request")
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Error("unexpected extra diagnostics request")
		}
	})
	for _, tc := range []struct {
		operation string
		userID    string
		want      []byte
		calls     int32
	}{
		{"diagnostics_state", "another-user", Err("account_identity_changed", nil), 0},
		{"diagnostics_state", owner, []byte(`{"ok":true,"value":` + state + `}`), 1},
		{"diagnostics_regenerate_token", owner, []byte(`{"ok":true,"value":{"token":"msk_synthetic"}}`), 4},
		{"diagnostics_delete", owner, OK(nil), 5},
	} {
		params, err := sjson.Marshal(map[string]any{
			"directory": directory, "action": map[string]string{"operation": tc.operation, "user_id": tc.userID},
		})
		if err != nil {
			t.Fatal(err)
		}
		fallback := &accountRustRecorder{}
		response := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params},
			&Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
		if fallback.called || !bytes.Equal(response, tc.want) || calls.Load() != tc.calls {
			t.Fatalf("%s: unexpected response or routing, requests=%d, rust=%v", tc.operation, calls.Load(), fallback.called)
		}
	}
}

func TestAccountDiagnosticsManagementWithoutNetworkDoesNotCallRust(t *testing.T) {
	for _, operation := range []string{"diagnostics_state", "diagnostics_regenerate_token", "diagnostics_delete"} {
		t.Run(operation, func(t *testing.T) {
			fallback := &accountRustRecorder{}
			params, err := sjson.Marshal(map[string]any{
				"directory": t.TempDir(),
				"action":    map[string]string{"operation": operation, "user_id": "synthetic-user"},
			})
			if err != nil {
				t.Fatal(err)
			}
			raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
			if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
				t.Fatalf("response=%s, rust=%v", raw, fallback.called)
			}
		})
	}
}

func TestAccountDiagnosticsManagementLegacyDirectoryWithoutNetworkUsesGoValidation(t *testing.T) {
	for _, operation := range []string{"diagnostics_state", "diagnostics_regenerate_token", "diagnostics_delete"} {
		t.Run(operation, func(t *testing.T) {
			legacy, directory := t.TempDir(), t.TempDir()
			seedPluginInstallAccount(t, legacy)
			params, err := sjson.Marshal(map[string]any{
				"directory": directory, "legacy_directory": legacy,
				"action": map[string]string{"operation": operation, "user_id": "synthetic-user"},
			})
			if err != nil {
				t.Fatal(err)
			}
			fallback := &accountRustRecorder{}
			raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
			if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
				t.Fatalf("response=%s rust=%v", raw, fallback.called)
			}
			if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
				t.Fatalf("adopted session missing: %v", err)
			}
			if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
				t.Fatalf("legacy session remains: %v", err)
			}
		})
	}

	params, err := sjson.Marshal(map[string]any{
		"directory": t.TempDir(), "legacy_directory": t.TempDir(),
		"action": map[string]string{"operation": "diagnostics_state", "user_id": ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s rust=%v", raw, fallback.called)
	}
}
