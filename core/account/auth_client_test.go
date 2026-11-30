package account

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

const syntheticUserJSON = `{"id":"synthetic-user","display_name":"合成用户","created_at":"2026-01-01T00:00:00Z"}`

func syntheticTokensJSON() string {
	return `{"access_token":"` + strings.Repeat("a", 64) + `","refresh_token":"` + strings.Repeat("b", 64) + `","token_type":"Bearer","expires_in":900,"user":` + syntheticUserJSON + `}`
}

func TestAccountAuthRequests(t *testing.T) {
	type observed struct{ method, path, auth, body string }
	requests := make(chan observed, 16)
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests <- observed{r.Method, r.URL.Path, r.Header.Get("Authorization"), string(body)}
		switch r.URL.Path {
		case "/v1/auth/providers":
			_, _ = io.WriteString(w, `{"providers":{"email":true,"google":false}}`)
		case "/v1/auth/challenges":
			_, _ = io.WriteString(w, `{"challenge_id":"synthetic-challenge","expires_in":300,"nonce":"synthetic-nonce"}`)
		case "/v1/auth/login", "/v1/auth/refresh":
			_, _ = io.WriteString(w, syntheticTokensJSON())
		case "/v1/users/me":
			if r.Method == "GET" {
				_, _ = io.WriteString(w, `{"user":`+syntheticUserJSON+`,"identities":[{"provider":"email","subject":"person@example.test"}]}`)
			}
		}
	})
	ctx := context.Background()
	token := strings.Repeat("a", 64)
	if providers, err := client.Providers(ctx); err != nil || !providers["email"] || providers["google"] {
		t.Fatalf("providers: %v, %v", providers, err)
	}
	if challenge, err := client.Challenge(ctx, "email", "person@example.test"); err != nil || challenge.ChallengeID != "synthetic-challenge" {
		t.Fatalf("challenge: %v", err)
	}
	if _, err := client.ChallengeDetailed(ctx, "google", ""); err != nil {
		t.Fatalf("ID-token challenge: %v", err)
	}
	if tokens, err := client.Login(ctx, "synthetic-challenge", "123456"); err != nil || tokens.User.ID != "synthetic-user" {
		t.Fatalf("login: %v", err)
	}
	if _, err := client.Refresh(ctx, strings.Repeat("b", 64)); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if profile, err := client.Profile(ctx, token); err != nil || len(profile.Identities) != 1 {
		t.Fatalf("profile: %v", err)
	}
	if err := client.Rename(ctx, "新昵称", token); err != nil {
		t.Fatal(err)
	}
	if err := client.Logout(ctx, token, true); err != nil {
		t.Fatal(err)
	}
	if err := client.DeleteAccount(ctx, token); err != nil {
		t.Fatal(err)
	}
	wants := []observed{
		{"GET", "/v1/auth/providers", "", ""},
		{"POST", "/v1/auth/challenges", "", `{"provider":"email","target":"person@example.test","purpose":"login"}`},
		{"POST", "/v1/auth/challenges", "", `{"provider":"google","target":"","purpose":"login"}`},
		{"POST", "/v1/auth/login", "", `{"challenge_id":"synthetic-challenge","credential":"123456"}`},
		{"POST", "/v1/auth/refresh", "", `{"refresh_token":"` + strings.Repeat("b", 64) + `"}`},
		{"GET", "/v1/users/me", "Bearer " + token, ""},
		{"PATCH", "/v1/users/me", "Bearer " + token, `{"display_name":"新昵称"}`},
		{"POST", "/v1/auth/logout", "Bearer " + token, `{"all":true}`},
		{"DELETE", "/v1/users/me", "Bearer " + token, ""},
	}
	for _, want := range wants {
		if got := <-requests; got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}
}

func TestAccountAuthPreflightNeverSendsInvalidInput(t *testing.T) {
	var sent atomic.Int32
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) { sent.Add(1) })
	ctx := context.Background()
	for _, c := range []struct{ provider, target string }{{"web", "x"}, {"email", " x"}, {"phone", ""}, {"apple", "x"}, {"anonymous", "msime-short"}, {"google", "http://127.0.0.1:80/callback"}, {"google", "http://127.0.0.1:01024/callback"}, {"google", "http://[::1]:65536/callback"}} {
		if _, err := client.Challenge(ctx, c.provider, c.target); err != Invalid {
			t.Errorf("%+v: %v", c, err)
		}
	}
	if _, err := client.Login(ctx, "", "123456"); err != Invalid {
		t.Errorf("login: %v", err)
	}
	if _, err := client.Refresh(ctx, strings.Repeat("B", 64)); err != Invalid {
		t.Errorf("refresh: %v", err)
	}
	if _, err := client.Profile(ctx, "short"); err != Invalid {
		t.Errorf("profile: %v", err)
	}
	for _, name := range []string{"", " leading", "trailing ", strings.Repeat("字", 65), "a\nb"} {
		if err := client.Rename(ctx, name, "token"); err != Invalid {
			t.Errorf("rename: %v", err)
		}
	}
	if sent.Load() != 0 {
		t.Fatalf("sent %d invalid requests", sent.Load())
	}
}

func TestAccountAuthRejectsMalformedBackendValues(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		path, body string
		call       func(*BackendClient) error
	}{
		{"providers", `{"providers":{"UPPER":true}}`, func(c *BackendClient) error { _, err := c.Providers(ctx); return err }},
		{"providers-missing", `{}`, func(c *BackendClient) error { _, err := c.Providers(ctx); return err }},
		{"challenge", `{"challenge_id":"x","expires_in":0}`, func(c *BackendClient) error { _, err := c.Challenge(ctx, "apple", ""); return err }},
		{"token-type", strings.Replace(syntheticTokensJSON(), "Bearer", "bearer", 1), func(c *BackendClient) error { _, err := c.Login(ctx, "challenge", "123456"); return err }},
		{"token-expiry", strings.Replace(syntheticTokensJSON(), `"expires_in":900`, `"expires_in":2592001`, 1), func(c *BackendClient) error { _, err := c.Refresh(ctx, strings.Repeat("b", 64)); return err }},
		{"token-user", strings.Replace(syntheticTokensJSON(), "synthetic-user", "", 1), func(c *BackendClient) error { _, err := c.Login(ctx, "challenge", "123456"); return err }},
	} {
		t.Run(c.path, func(t *testing.T) {
			client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, c.body) })
			if err := c.call(client); err != Unavailable {
				t.Fatalf("got %v", err)
			}
		})
	}
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		_, _ = io.WriteString(w, `{"error":{"code":"recent_login_required"}}`)
	})
	if err := client.DeleteAccount(ctx, "token"); err != Forbidden {
		t.Fatalf("old delete error: %v", err)
	}
	if err := client.DeleteAccountDetailed(ctx, "token"); err.(Failure).Code() != "account_recent_login_required" {
		t.Fatalf("detailed delete error: %v", err)
	}
}
