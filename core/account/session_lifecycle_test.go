package account

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"
)

func syntheticProfileJSON() string {
	return `{"user":` + syntheticUserJSON + `,"identities":[{"provider":"email","subject":"person@example.test"}]}`
}

func TestSessionLoginIdentityAndCleanup(t *testing.T) {
	for _, sameUser := range []bool{false, true} {
		t.Run(map[bool]string{false: "different-user", true: "same-user"}[sameUser], func(t *testing.T) {
			session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, syntheticTokensJSON())
			})
			previous := seedSession(t, store, false, true)
			if !sameUser {
				previous.Tokens.User.ID = "previous-user"
				if err := store.Save(previous); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _, generation, err := session.CredentialsWithGeneration(ctx, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			cleaned := false
			_, err = session.SignInWithCleanup(ctx, "synthetic-challenge", "123456", func(owner string) {
				cleaned = true
				current, err := store.Load()
				if err != nil || current == nil || current.Tokens.User.ID != "synthetic-user" || owner != "previous-user" {
					t.Errorf("cleanup did not run after saving the replacement: %v", err)
				}
			})
			if err != nil || cleaned == sameUser {
				t.Fatalf("login cleanup: %v, called=%v", err, cleaned)
			}
			current, err := store.Load()
			if err != nil || current == nil || current.SessionID == nil || sameSessionID(previous.SessionID, current.SessionID) {
				t.Fatalf("login reused the previous login identity: %v", err)
			}
			wrote := false
			if err := session.WithGeneration(generation, nil, func() error { wrote = true; return nil }); err != Cancelled || wrote {
				t.Fatalf("old login still authorized local writes: %v", err)
			}
		})
	}
}

func TestSessionForgetCancelsPendingLogin(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, syntheticTokensJSON())
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	result := make(chan error, 1)
	go func() { _, err := session.SignIn(ctx, "synthetic-challenge", "123456"); result <- err }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("login did not start")
	}
	if err := session.Forget(ctx); err != nil {
		t.Fatal(err)
	}
	// 先取消等待再开放响应会把测试变成网络取消；这里让已发出的正常成功响应到达保存守卫。
	unblock()
	if err := <-result; err != Cancelled {
		t.Fatalf("pending login survived forget: %v", err)
	}
	if saved, err := store.Load(); err != nil || saved != nil {
		t.Fatalf("pending login recreated a session: %v", err)
	}
}

func TestSessionLogoutClearsBeforeRemoteFailure(t *testing.T) {
	var store *FileSessionStorage
	var cleaned atomic.Bool
	session, actual := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/auth/logout" || !cleaned.Load() {
			t.Error("remote logout ran before local cleanup")
		}
		if saved, err := store.Load(); err != nil || saved != nil {
			t.Errorf("remote logout found a local session: %v", err)
		}
		w.WriteHeader(503)
	})
	store = actual
	seedSession(t, store, false, true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := session.LogoutWithCleanup(ctx, true, func(owner *string) {
		if owner == nil || *owner != "synthetic-user" {
			t.Error("cleanup lost the old owner")
		}
		cleaned.Store(true)
	}); err != Unavailable {
		t.Fatalf("remote failure: %v", err)
	}
	if user, err := session.Status(); err != nil || user != nil {
		t.Fatalf("remote failure restored the local session: %v", err)
	}
}

func TestSessionProfileRetriesOnlyOneUnauthorized(t *testing.T) {
	for _, code := range []int{200, 401, 403} {
		for _, retryFails := range []bool{false, true} {
			t.Run(http.StatusText(code)+map[bool]string{false: "-success", true: "-failure"}[retryFails], func(t *testing.T) {
				var profiles, refreshes atomic.Int32
				session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/v1/auth/refresh" {
						refreshes.Add(1)
						_, _ = io.WriteString(w, strings.ReplaceAll(strings.ReplaceAll(syntheticTokensJSON(), strings.Repeat("a", 64), strings.Repeat("c", 64)), strings.Repeat("b", 64), strings.Repeat("d", 64)))
						return
					}
					attempt := profiles.Add(1)
					if attempt == 1 && code != 200 || attempt > 1 && retryFails {
						w.WriteHeader(code)
						return
					}
					want := strings.Repeat("a", 64)
					if attempt > 1 {
						want = strings.Repeat("c", 64)
					}
					if r.Header.Get("Authorization") != "Bearer "+want {
						t.Error("profile used the wrong credential")
					}
					_, _ = io.WriteString(w, syntheticProfileJSON())
				})
				seedSession(t, store, false, true)
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_, err := session.Profile(ctx)
				wantProfiles, wantRefreshes := int32(1), int32(0)
				var want error
				if code == 403 {
					want = Forbidden
				} else if code == 401 {
					wantProfiles, wantRefreshes = 2, 1
					if retryFails {
						want = Unauthorized
					}
				}
				if err != want || profiles.Load() != wantProfiles || refreshes.Load() != wantRefreshes {
					t.Fatalf("result=%v, profiles=%d, refreshes=%d", err, profiles.Load(), refreshes.Load())
				}
			})
		}
	}
}

func TestSessionProfileRejectsForeignSameUserLogin(t *testing.T) {
	for _, code := range []int{200, 401} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			var requests atomic.Int32
			var store *FileSessionStorage
			var replacement SavedSession
			session, actual := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.URL.Path != "/v1/users/me" {
					t.Error("retried an old login after replacement")
				}
				if err := store.Save(replacement); err != nil {
					t.Error(err)
				}
				w.WriteHeader(code)
				_, _ = io.WriteString(w, syntheticProfileJSON())
			})
			store = actual
			replacement = seedSession(t, store, false, true)
			id := uuid.NewV4()
			replacement.SessionID = &id
			// 与原 Rust 重登回归一致，新登录同时签发新令牌。
			replacement.Tokens.AccessToken = strings.Repeat("e", 64)
			replacement.Tokens.RefreshToken = strings.Repeat("f", 64)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if _, err := session.Profile(ctx); err != Cancelled || requests.Load() != 1 {
				t.Fatalf("stale result/retry escaped the guard: %v, requests=%d", err, requests.Load())
			}
		})
	}
}

func TestSessionDeleteOnlyClearsAfterSuccess(t *testing.T) {
	for _, code := range []int{204, 403} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "DELETE" {
					t.Error("unexpected deletion request")
				}
				w.WriteHeader(code)
			})
			seedSession(t, store, false, true)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			err := session.DeleteAccountDetailed(ctx)
			if code == 204 && err != nil {
				t.Fatal(err)
			}
			if code == 403 {
				failure, ok := err.(Failure)
				if !ok || failure.Err != Forbidden {
					t.Fatalf("lost the detailed deletion error: %v", err)
				}
			}
			if saved, err := store.Load(); err != nil || (saved == nil) != (code == 204) {
				t.Fatalf("deletion cleared the wrong local state: %v", err)
			}
		})
	}
}
