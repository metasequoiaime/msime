package account

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func sharedTokenSessions(t *testing.T, handler http.HandlerFunc) (*Session, *Session, *FileSessionStorage, *AnonymousSessionStorage) {
	t.Helper()
	directory := t.TempDir()
	api, _ := testClient(t, handler)
	accountStore := NewFileSessionStorage(directory, NativeLayout)
	anonymousStore := NewAnonymousSessionStorage(directory)
	anonymous := syntheticSavedSession(t)
	anonymous.Tokens.User.ID = "anonymous-user"
	anonymous.Tokens.AccessToken = strings.Repeat("e", 64)
	anonymous.Tokens.RefreshToken = strings.Repeat("f", 64)
	anonymous.ExpiresAtUnixMS = uint64(time.Now().UnixMilli()) + 900000
	if err := anonymousStore.Save(anonymous); err != nil {
		t.Fatal(err)
	}
	return NewSession(api, accountStore), NewSession(api, anonymousStore), accountStore, anonymousStore
}

func TestSharedAccessTokenPreferenceAndIdentityBinding(t *testing.T) {
	var requests atomic.Int32
	account, anonymous, accountStore, _ := sharedTokenSessions(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(500)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if token, err := SharedAccessTokenIn(ctx, account, anonymous, nil, nil); err != nil || !token.Anonymous || token.UserID != "anonymous-user" {
		t.Fatalf("unsigned-in fallback: %v", err)
	}
	seedSession(t, accountStore, false, true)
	if token, err := SharedAccessTokenIn(ctx, account, anonymous, nil, nil); err != nil || token.Anonymous || token.UserID != "synthetic-user" {
		t.Fatalf("signed-in account did not take precedence: %v", err)
	}
	expected := "anonymous-user"
	if token, err := SharedAccessTokenIn(ctx, account, anonymous, nil, &expected); err != nil || !token.Anonymous || token.UserID != expected {
		t.Fatalf("bound anonymous identity switched to the signed-in user: %v", err)
	}
	expected = "missing-user"
	if _, err := SharedAccessTokenIn(ctx, account, anonymous, nil, &expected); err != Cancelled || requests.Load() != 0 {
		t.Fatalf("identity miss contacted the backend or fell back: %v", err)
	}
}

func TestSharedAccessTokenOnlyFallsBackAfterRevocation(t *testing.T) {
	for _, code := range []int{401, 503} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			var requests atomic.Int32
			account, anonymous, accountStore, _ := sharedTokenSessions(t, func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.URL.Path != "/v1/auth/refresh" {
					t.Error("unexpected shared credential request")
				}
				w.WriteHeader(code)
			})
			seedSession(t, accountStore, true, true)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			token, err := SharedAccessTokenIn(ctx, account, anonymous, nil, nil)
			if code == 401 {
				if err != nil || !token.Anonymous || token.UserID != "anonymous-user" {
					t.Fatalf("revoked account did not use the existing anonymous session: %v", err)
				}
			} else if err != Unavailable {
				t.Fatalf("backend outage silently switched identities: %v", err)
			}
			if requests.Load() != 1 {
				t.Fatal("shared access performed extra refreshes")
			}
		})
	}
}

func TestSharedAccessTokenRetriesOnceWithTheSameIdentity(t *testing.T) {
	var operations, refreshes atomic.Int32
	account, anonymous, accountStore, _ := sharedTokenSessions(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/auth/refresh" {
			refreshes.Add(1)
			_, _ = io.WriteString(w, strings.ReplaceAll(strings.ReplaceAll(syntheticTokensJSON(), strings.Repeat("a", 64), strings.Repeat("c", 64)), strings.Repeat("b", 64), strings.Repeat("d", 64)))
			return
		}
		attempt := operations.Add(1)
		want := strings.Repeat("a", 64)
		if attempt > 1 {
			want = strings.Repeat("c", 64)
		}
		if r.Header.Get("Authorization") != "Bearer "+want {
			t.Error("shared request changed account instead of refreshing")
		}
		w.WriteHeader(401)
	})
	seedSession(t, accountStore, false, true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _, err := WithSharedAccessToken(ctx, account, anonymous, nil, func(api *BackendClient, token string) (bool, error) {
		err := api.DeleteAccountDetailed(ctx, token)
		return err == nil, err
	})
	failure, ok := err.(Failure)
	if !ok || !failure.IsUnauthorized() || operations.Load() != 2 || refreshes.Load() != 1 {
		t.Fatalf("shared retry contract changed: %v, operations=%d, refreshes=%d", err, operations.Load(), refreshes.Load())
	}
}

func TestSharedAccessTokenNeverRetriesAnOperationAsAnotherUser(t *testing.T) {
	for _, bound := range []bool{false, true} {
		var operations atomic.Int32
		var accountStore *FileSessionStorage
		account, anonymous, files, _ := sharedTokenSessions(t, func(w http.ResponseWriter, r *http.Request) {
			operations.Add(1)
			if err := accountStore.Clear(); err != nil {
				t.Error(err)
			}
			w.WriteHeader(401)
		})
		accountStore = files
		seedSession(t, files, false, true)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var expected *string
		owner := "synthetic-user"
		if bound {
			expected = &owner
		}
		_, _, err := WithSharedAccessToken(ctx, account, anonymous, expected, func(api *BackendClient, token string) (bool, error) {
			err := api.DeleteAccountDetailed(ctx, token)
			return err == nil, err
		})
		wantCode := "account_cancelled"
		if bound {
			wantCode = "account_identity_changed"
		}
		failure, ok := err.(Failure)
		if !ok || failure.Code() != wantCode || operations.Load() != 1 {
			t.Fatalf("old user operation escaped into the anonymous account: %v", err)
		}
	}
}
