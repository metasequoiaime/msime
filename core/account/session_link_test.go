package account

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"
)

func issuedTokensJSON(access, refresh string) string {
	return strings.ReplaceAll(strings.ReplaceAll(syntheticTokensJSON(), strings.Repeat("a", 64), strings.Repeat(access, 64)), strings.Repeat("b", 64), strings.Repeat(refresh, 64))
}

func TestSessionLinksUseTheReplacementSessionAndPurpose(t *testing.T) {
	var mu sync.Mutex
	type request struct {
		path, token string
		fields      map[string]string
	}
	var received []request
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		fields := make(map[string]string)
		if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
			t.Error(err)
		}
		mu.Lock()
		defer mu.Unlock()
		received = append(received, request{r.URL.Path, r.Header.Get("Authorization"), fields})
		switch len(received) {
		case 1, 3:
			_, _ = io.WriteString(w, `{"challenge_id":"synthetic-challenge","expires_in":300,"nonce":"synthetic-nonce"}`)
		case 2:
			_, _ = io.WriteString(w, issuedTokensJSON("e", "f"))
		case 4:
			_, _ = io.WriteString(w, issuedTokensJSON("1", "2"))
		case 5:
			_, _ = io.WriteString(w, `{"authorization_url":"https://appleid.apple.com/auth/authorize?state=synthetic-state","expires_in":300}`)
		case 6:
			_, _ = io.WriteString(w, issuedTokensJSON("3", "4"))
		default:
			t.Error("link unexpectedly refreshed or retried")
			w.WriteHeader(500)
		}
	})
	original := seedSession(t, store, false, true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	userID, _, generation, err := session.CredentialsWithGeneration(ctx, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	challenge, err := session.LinkRequestCode(ctx, "email", "person@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if saved, err := store.Load(); err != nil || saved == nil || !reflect.DeepEqual(*saved, original) {
		t.Fatal("requesting a link code changed the local session")
	}
	if _, err := session.LinkEmail(ctx, challenge.ChallengeID, "123456"); err != nil {
		t.Fatal(err)
	}
	linked, err := store.Load()
	if err != nil || linked == nil || linked.Tokens.AccessToken != strings.Repeat("e", 64) || sameSessionID(linked.SessionID, original.SessionID) {
		t.Fatalf("link did not publish a fresh login identity: %v", err)
	}
	if err := session.WithGeneration(generation, &userID, func() error { t.Error("old login wrote after linking"); return nil }); err != Cancelled {
		t.Fatalf("link did not invalidate the previous generation: %v", err)
	}
	google, err := session.LinkGoogleIDTokenChallenge(ctx)
	if err != nil || google.Nonce == nil {
		t.Fatalf("Google link nonce: %v", err)
	}
	if _, err := session.LinkGoogleIDToken(ctx, google.ChallengeID, "a.b.c"); err != nil {
		t.Fatal(err)
	}
	started, err := session.LinkAppleWebStart(ctx, "app.msime.android")
	if err != nil {
		t.Fatal(err)
	}
	grant := strings.Repeat("g", 42) + "A"
	if _, err := session.LinkAppleWeb(ctx, grant, started.CodeVerifier); err != nil {
		t.Fatal(err)
	}
	if saved, err := store.Load(); err != nil || saved == nil || saved.Tokens.AccessToken != strings.Repeat("3", 64) || saved.Tokens.RefreshToken != strings.Repeat("4", 64) {
		t.Fatalf("Apple link did not preserve the server-issued session: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(received) != 6 {
		t.Fatalf("link request count: %d", len(received))
	}
	for i, digit := range []string{"a", "a", "e", "e", "1", "1"} {
		if received[i].token != "Bearer "+strings.Repeat(digit, 64) {
			t.Errorf("request %d used a superseded session", i)
		}
	}
	if received[0].path != "/v1/auth/challenges" || received[0].fields["provider"] != "email" || received[0].fields["purpose"] != "link" || received[0].fields["target"] != "person@example.test" || received[1].path != "/v1/auth/login" || received[1].fields["credential"] != "123456" {
		t.Error("email link request changed")
	}
	if received[2].path != "/v1/auth/challenges" || received[2].fields["provider"] != "google" || received[2].fields["target"] != "" || received[2].fields["purpose"] != "link" || received[3].fields["credential"] != "a.b.c" {
		t.Error("Google link request changed")
	}
	if received[4].path != "/v1/auth/apple/web" || received[4].fields["purpose"] != "link" || received[4].fields["code_challenge"] != codeChallenge(started.CodeVerifier) || received[5].path != "/v1/auth/apple/web/login" || received[5].fields["code_verifier"] != started.CodeVerifier || received[5].fields["grant"] != grant {
		t.Error("Apple link request changed or leaked its verifier")
	}
}

func TestSessionLinkRefusalsNeverRefreshOrReplaceTheSession(t *testing.T) {
	for _, row := range []struct {
		status       int
		server, code string
	}{
		{401, "invalid_credentials", "account_unauthorized"},
		{409, "identity_already_linked", "account_conflict"},
		{403, "recent_login_required", "account_recent_login_required"},
		{429, "rate_limit_exceeded", "account_rate_limited"},
	} {
		t.Run(row.code, func(t *testing.T) {
			var requests atomic.Int32
			session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.URL.Path != "/v1/auth/login" {
					t.Error("link completion refreshed after credential rejection")
				}
				w.Header().Set("Retry-After", "60")
				w.WriteHeader(row.status)
				_, _ = io.WriteString(w, `{"error":{"code":"`+row.server+`"}}`)
			})
			original := seedSession(t, store, false, true)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _, generation, err := session.CredentialsWithGeneration(ctx, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = session.LinkEmail(ctx, "synthetic-challenge", "000000")
			failure, ok := err.(Failure)
			if !ok || failure.Code() != row.code || requests.Load() != 1 || failure.RetryAfterSeconds == nil || *failure.RetryAfterSeconds != 60 {
				t.Fatalf("link refusal: %v, requests=%d", err, requests.Load())
			}
			if saved, err := store.Load(); err != nil || saved == nil || !reflect.DeepEqual(*saved, original) {
				t.Fatal("link refusal replaced the local session")
			}
			if err := session.WithGeneration(generation, nil, func() error { return nil }); err != nil {
				t.Fatal("link refusal invalidated the still-current login")
			}
		})
	}
}

func TestSessionLinkChallengeCanRefreshOnceBeforeBinding(t *testing.T) {
	var attempts atomic.Int32
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch attempts.Add(1) {
		case 1:
			if r.URL.Path != "/v1/auth/challenges" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
				t.Error("first challenge did not use the existing login")
			}
			w.WriteHeader(401)
			_, _ = io.WriteString(w, `{"error":{"code":"invalid_credentials"}}`)
		case 2:
			if r.URL.Path != "/v1/auth/refresh" {
				t.Error("challenge rejection did not refresh first")
			}
			_, _ = io.WriteString(w, issuedTokensJSON("c", "d"))
		case 3:
			if r.URL.Path != "/v1/auth/challenges" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("c", 64) {
				t.Error("retried challenge used a spent credential")
			}
			_, _ = io.WriteString(w, `{"challenge_id":"synthetic-challenge","expires_in":300}`)
		default:
			t.Error("challenge retried more than once")
			w.WriteHeader(500)
		}
	})
	original := seedSession(t, store, false, true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := session.LinkRequestCode(ctx, "email", "person@example.test"); err != nil || attempts.Load() != 3 {
		t.Fatalf("link challenge authentication retry: %v", err)
	}
	if saved, err := store.Load(); err != nil || saved == nil || saved.Tokens.RefreshToken != strings.Repeat("d", 64) || !sameSessionID(original.SessionID, saved.SessionID) {
		t.Fatal("challenge refresh changed the login identity")
	}
}

func TestSessionLinkDiscardsResultsForChangedIdentity(t *testing.T) {
	for _, mode := range []string{"foreign-login", "wrong-result-user"} {
		t.Run(mode, func(t *testing.T) {
			var store *FileSessionStorage
			var replacement SavedSession
			session, files := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
				body := issuedTokensJSON("c", "d")
				if mode == "foreign-login" {
					if err := store.Save(replacement); err != nil {
						t.Error(err)
					}
				} else {
					body = strings.Replace(body, "synthetic-user", "other-user", 1)
				}
				_, _ = io.WriteString(w, body)
			})
			store = files
			original := seedSession(t, store, false, true)
			replacement = cloneSaved(original)
			id := uuid.NewV4()
			replacement.SessionID = &id
			replacement.Tokens.AccessToken = strings.Repeat("e", 64)
			replacement.Tokens.RefreshToken = strings.Repeat("f", 64)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, err := session.LinkEmail(ctx, "synthetic-challenge", "123456")
			failure, ok := err.(Failure)
			want, preserved := Cancelled, replacement
			if mode == "wrong-result-user" {
				want, preserved = Unavailable, original
			}
			if !ok || failure.Err != want {
				t.Fatalf("unexpected link identity error: %v", err)
			}
			if saved, err := store.Load(); err != nil || saved == nil || !reflect.DeepEqual(*saved, preserved) {
				t.Fatal("link completion overwrote a different login")
			}
		})
	}
}

func TestSessionLinkWithoutAccountAndInvalidInputNeverSends(t *testing.T) {
	var requests atomic.Int32
	session, _ := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(500) })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	valid := []func() error{
		func() error { _, err := session.LinkRequestCode(ctx, "email", "person@example.test"); return err },
		func() error { _, err := session.LinkGoogleIDTokenChallenge(ctx); return err },
		func() error { _, err := session.LinkAppleWebStart(ctx, "app.msime.android"); return err },
		func() error { _, err := session.LinkEmail(ctx, "synthetic-challenge", "123456"); return err },
		func() error { _, err := session.LinkGoogleIDToken(ctx, "synthetic-challenge", "a.b.c"); return err },
		func() error {
			_, err := session.LinkAppleWeb(ctx, strings.Repeat("g", 42)+"A", strings.Repeat("v", 43))
			return err
		},
	}
	for _, call := range valid {
		failure, ok := call().(Failure)
		if !ok || !failure.IsUnauthorized() || failure.NetworkFailure {
			t.Fatal("unsigned-in link did not fail locally")
		}
	}
	invalid := []func() error{
		func() error { _, err := session.LinkRequestCode(ctx, "google", ""); return err },
		func() error { _, err := session.LinkRequestCode(ctx, "email", ""); return err },
		func() error { _, err := session.LinkAppleWebStart(ctx, "App.Msime"); return err },
		func() error { _, err := session.LinkEmail(ctx, "synthetic-challenge", "12345"); return err },
		func() error {
			_, err := session.LinkGoogleIDToken(ctx, "synthetic-challenge", "not-a-token")
			return err
		},
		func() error {
			_, err := session.LinkAppleWeb(ctx, strings.Repeat("g", 42)+"h", strings.Repeat("v", 43))
			return err
		},
	}
	for _, call := range invalid {
		failure, ok := call().(Failure)
		if !ok || failure.Err != Invalid {
			t.Fatal("invalid link input did not take precedence over account status")
		}
	}
	if requests.Load() != 0 {
		t.Fatal("unsigned-in or invalid link contacted the backend")
	}
}
