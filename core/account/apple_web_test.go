package account

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAppleWebPKCEMatchesOriginalIndependentVector(t *testing.T) {
	// 原 sign_in_tests.rs 使用 Python hashlib/base64 独立计算的向量。
	const verifier = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
	if codeChallenge(verifier) != "6oZqdX5MOLq_qBJ8vppAnT4fk6AP8UiP9zX8-Rev_9A" {
		t.Fatal("PKCE S256 digest changed")
	}
	if !validCodeVerifier(verifier) || !validCodeVerifier(strings.Repeat("a~.-_", 25)) {
		t.Fatal("original verifier alphabet changed")
	}
	for _, value := range []string{strings.Repeat("a", 42), strings.Repeat("a", 129), strings.Repeat("a", 43) + "=", strings.Repeat("a", 43) + "+"} {
		if validCodeVerifier(value) {
			t.Fatal("invalid PKCE verifier accepted")
		}
	}
	if !validBase64URLToken(strings.Repeat("g", 42)+"A") || validBase64URLToken(strings.Repeat("g", 42)+"h") {
		t.Fatal("noncanonical base64url trailing bits accepted")
	}
}

func TestAppleWebStartSendsOnlyDigestAndLoginPersistsSession(t *testing.T) {
	var mu sync.Mutex
	var requests []map[string]string
	var expectedVerifier string
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		var fields map[string]string
		if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
			t.Error(err)
		}
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, fields)
		switch r.URL.Path {
		case "/v1/auth/apple/web":
			if fields["code_challenge_method"] != "S256" || fields["purpose"] != "login" || fields["app"] != "app.msime.android" || !validBase64URLToken(fields["code_challenge"]) || len(fields) != 4 {
				t.Error("PKCE start leaked the verifier or changed the request")
			}
			_, _ = io.WriteString(w, `{"authorization_url":"https://appleid.apple.com/auth/authorize?state=synthetic-state","expires_in":300}`)
		case "/v1/auth/apple/web/login":
			if fields["grant"] != strings.Repeat("g", 42)+"A" || fields["code_verifier"] != expectedVerifier || len(fields) != 2 {
				t.Error("web login changed the callback grant or private verifier")
			}
			_, _ = io.WriteString(w, syntheticTokensJSON())
		default:
			t.Error("unexpected web login endpoint")
			w.WriteHeader(500)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	first, err := session.AppleWebStart(ctx, "app.msime.android")
	if err != nil {
		t.Fatal(err)
	}
	second, err := session.AppleWebStart(ctx, "app.msime.android")
	if err != nil || first.CodeVerifier == second.CodeVerifier || len(first.CodeVerifier) != 43 || !validBase64URLToken(first.CodeVerifier) || first.ExpiresIn != 300 || first.AuthorizationURL != "https://appleid.apple.com/auth/authorize?state=synthetic-state" {
		t.Fatalf("web start did not return a fresh private verifier: %v", err)
	}
	mu.Lock()
	if len(requests) != 2 || requests[0]["code_challenge"] != codeChallenge(first.CodeVerifier) || requests[1]["code_challenge"] != codeChallenge(second.CodeVerifier) {
		t.Error("web start sent a different S256 digest")
	}
	expectedVerifier = second.CodeVerifier
	mu.Unlock()
	if user, err := session.SignInAppleWeb(ctx, strings.Repeat("g", 42)+"A", second.CodeVerifier); err != nil || user.ID != "synthetic-user" {
		t.Fatalf("web login: %v", err)
	}
	if saved, err := store.Load(); err != nil || saved == nil || saved.Tokens.User.ID != "synthetic-user" || saved.SessionID == nil {
		t.Fatalf("web login did not publish a guarded session: %v", err)
	}
}

func TestAppleWebRejectsInvalidInputsBeforeNetwork(t *testing.T) {
	var requests atomic.Int32
	session, _ := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(500) })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, app := range []string{"", "App.msime.android", "app..android", "app.msime.android.", "app.1msime", "app.msime/android", "app.msime android", strings.Repeat("a", 129)} {
		if _, err := session.AppleWebStart(ctx, app); err != Invalid {
			t.Fatalf("invalid application id reached the network: %v", err)
		}
	}
	for _, row := range []struct{ grant, verifier string }{
		{strings.Repeat("g", 42) + "h", strings.Repeat("v", 43)},
		{strings.Repeat("g", 42) + "A", "short"},
		{strings.Repeat("g", 42) + "A", strings.Repeat("v", 129)},
	} {
		if _, err := session.SignInAppleWeb(ctx, row.grant, row.verifier); err != Invalid {
			t.Fatalf("invalid callback credential reached the network: %v", err)
		}
	}
	if requests.Load() != 0 {
		t.Fatal("invalid web login input sent a request")
	}
}
