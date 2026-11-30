package svc

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/account"
)

func TestAccountHuaweiChallengeUsesGo(t *testing.T) {
	directory := t.TempDir()
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/auth/challenges" {
			t.Errorf("unexpected Huawei challenge request: %s %s", r.Method, r.URL.Path)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), `"provider":"huawei"`) || !strings.Contains(string(body), `"target":""`) {
			t.Errorf("unexpected Huawei challenge body: %s", body)
		}
		_, _ = io.WriteString(w, `{"challenge_id":"synthetic-huawei-challenge","expires_in":300,"nonce":"synthetic-huawei-nonce"}`)
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"huawei_challenge"}}`),
	}, &Deps{Network: network, Rust: fallback})
	if fallback.called || string(raw) != `{"ok":true,"value":{"challengeId":"synthetic-huawei-challenge","expiresIn":300,"nonce":"synthetic-huawei-nonce"}}` {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountHuaweiLoginUsesGoAndWritesSession(t *testing.T) {
	directory := t.TempDir()
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/auth/login" {
			t.Errorf("unexpected Huawei login request: %s %s", r.Method, r.URL.Path)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), `"challenge_id":"synthetic-huawei-challenge"`) || !strings.Contains(string(body), `"credential":"header.payload.signature"`) {
			t.Errorf("unexpected Huawei login body: %s", body)
		}
		_, _ = io.WriteString(w, `{"access_token":"`+strings.Repeat("a", 64)+`","refresh_token":"`+strings.Repeat("b", 64)+`","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-huawei-user","display_name":"Synthetic Huawei User","created_at":"2026-01-01T00:00:00Z"}}`)
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"huawei_login","challenge_id":"synthetic-huawei-challenge","id_token":"header.payload.signature"}}`),
	}, &Deps{Network: network, Rust: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"id":"synthetic-huawei-user"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("Huawei session missing: %v", err)
	}
}

func TestAccountLegacyHuaweiChallengeUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-huawei-user"},
		},
		ExpiresAtUnixMS: 4102444800000,
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"challenge_id":"synthetic-huawei-challenge","expires_in":300,"nonce":"synthetic-huawei-nonce"}`)
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"huawei_challenge"}}`),
	}, &Deps{Network: network, Rust: fallback})
	if fallback.called || !strings.Contains(string(raw), `"challengeId":"synthetic-huawei-challenge"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

func TestAccountHuaweiChallengeWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"huawei_challenge"}}`),
	}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountHuaweiLoginWithoutNetworkValidatesAndDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"huawei_login","challenge_id":"synthetic-challenge","id_token":"synthetic-token"}}`)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	fallback = &accountRustRecorder{}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"huawei_login","challenge_id":"","id_token":""}}`)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s, rust=%v", raw, fallback.called)
	}
}
