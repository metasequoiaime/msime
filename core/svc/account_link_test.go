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
)

func TestAccountLinkPurposeUsesGo(t *testing.T) {
	directory := t.TempDir()
	if err := account.NewFileSessionStorage(directory, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user", DisplayName: "Synthetic User", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	challengeRequests, loginRequests := 0, 0
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected link authorization: %q", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/v1/auth/challenges":
			challengeRequests++
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(body), `"provider":"email"`) || !strings.Contains(string(body), `"purpose":"link"`) {
				t.Errorf("unexpected link challenge body: %s", body)
			}
			_, _ = io.WriteString(w, `{"challenge_id":"synthetic-link-challenge","expires_in":300}`)
		case "/v1/auth/login":
			loginRequests++
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(body), `"challenge_id":"synthetic-link-challenge"`) || !strings.Contains(string(body), `"credential":"123456"`) {
				t.Errorf("unexpected link login body: %s", body)
			}
			_, _ = io.WriteString(w, `{"access_token":"`+strings.Repeat("c", 64)+`","refresh_token":"`+strings.Repeat("d", 64)+`","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-user","display_name":"Synthetic User","created_at":"2026-01-01T00:00:00Z"}}`)
		default:
			t.Errorf("unexpected link request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	fallback := &accountRustRecorder{}
	challenge := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"request_code","provider":"email","target":"person@example.test","purpose":"link"}}`),
	}, &Deps{Network: network, Rust: fallback})
	if fallback.called || !strings.Contains(string(challenge), `"challengeId":"synthetic-link-challenge"`) {
		t.Fatalf("link challenge=%s, rust=%v", challenge, fallback.called)
	}
	login := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"login","challenge_id":"synthetic-link-challenge","code":"123456","purpose":"link"}}`),
	}, &Deps{Network: network, Rust: fallback})
	if fallback.called || !strings.Contains(string(login), `"id":"synthetic-user"`) || challengeRequests != 1 || loginRequests != 1 {
		t.Fatalf("link login=%s, challenges=%d, logins=%d, rust=%v", login, challengeRequests, loginRequests, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("linked session missing: %v", err)
	}
}
