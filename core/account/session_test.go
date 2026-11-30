package account

import (
	"context"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"
)

type observedWaitContext struct {
	context.Context
	once    sync.Once
	arrived chan<- struct{}
}

func TestSessionRefreshDiscardInvalidatesForeignSameUserLogin(t *testing.T) {
	for _, exhausted := range []bool{false, true} {
		t.Run(map[bool]string{false: "available", true: "exhausted"}[exhausted], func(t *testing.T) {
			testDiscardedRefreshGeneration(t, exhausted)
		})
	}
}

func testDiscardedRefreshGeneration(t *testing.T, exhausted bool) {
	store := NewFileSessionStorage(t.TempDir(), NativeLayout)
	original := seedSession(t, store, false, true)
	replacement := cloneSaved(original)
	id := uuid.MustParse("00000000-0000-4000-8000-000000000002")
	replacement.SessionID = &id
	replacement.Tokens.AccessToken = strings.Repeat("e", 64)
	replacement.Tokens.RefreshToken = strings.Repeat("f", 64)
	api, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		// 原实现也显式处理不遵守刷新锁的旧写入方；此处以实际文件替换复现同账号重新登录。
		if err := store.Save(replacement); err != nil {
			t.Error(err)
			w.WriteHeader(500)
			return
		}
		_, _ = io.WriteString(w, syntheticTokensJSON())
	})
	session := NewSession(api, store)
	if exhausted {
		session.state.generation = math.MaxUint64 - 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	userID, token, generation, err := session.CredentialsWithGeneration(ctx, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := error(Cancelled)
	if exhausted {
		want = Unavailable
	}
	if _, err := session.AccessToken(ctx, &token); err != want {
		t.Fatalf("refresh did not discard the old login: %v", err)
	}
	wrote := false
	err = session.WithGeneration(generation, &userID, func() error { wrote = true; return nil })
	if err != want || wrote {
		t.Fatalf("old generation authorized a write after the same user logged in elsewhere: %v, wrote=%v", err, wrote)
	}
}

func (ctx *observedWaitContext) Done() <-chan struct{} {
	ctx.once.Do(func() { ctx.arrived <- struct{}{} })
	return ctx.Context.Done()
}

func sessionFixture(t *testing.T, handler http.HandlerFunc) (*Session, *FileSessionStorage) {
	t.Helper()
	// 先注册目录清理，再注册网络清理，避免在途请求还没退出就删除会话目录。
	directory := t.TempDir()
	api, _ := testClient(t, handler)
	store := NewFileSessionStorage(directory, NativeLayout)
	return NewSession(api, store), store
}

func seedSession(t *testing.T, store *FileSessionStorage, expired bool, sessionID bool) SavedSession {
	t.Helper()
	saved := syntheticSavedSession(t)
	if expired {
		saved.ExpiresAtUnixMS = 1
	} else {
		saved.ExpiresAtUnixMS = uint64(time.Now().UnixMilli()) + 900000
	}
	if !sessionID {
		saved.SessionID = nil
	}
	if err := store.Save(saved); err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestSessionRefreshSingleFlightSuccessAndFailure(t *testing.T) {
	for _, status := range []int{200, 503} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			const workers = 32
			var requests atomic.Int32
			var success atomic.Bool
			success.Store(status == 200)
			release := make(chan struct{})
			var releaseOnce sync.Once
			unblock := func() { releaseOnce.Do(func() { close(release) }) }
			session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/auth/refresh" {
					t.Errorf("unexpected path: %s", r.URL.Path)
					w.WriteHeader(500)
					return
				}
				requests.Add(1)
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
				if !success.Load() {
					w.WriteHeader(503)
					_, _ = io.WriteString(w, `{"error":{"code":"server_busy"}}`)
					return
				}
				_, _ = io.WriteString(w, strings.ReplaceAll(strings.ReplaceAll(syntheticTokensJSON(), strings.Repeat("a", 64), strings.Repeat("c", 64)), strings.Repeat("b", 64), strings.Repeat("d", 64)))
			})
			original := seedSession(t, store, true, true)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			t.Cleanup(cancel)
			t.Cleanup(unblock)
			arrived := make(chan struct{}, workers)
			type result struct {
				token string
				err   error
			}
			results := make(chan result, workers)
			start := make(chan struct{})
			for range workers {
				go func() {
					<-start
					token, err := session.AccessToken(&observedWaitContext{Context: ctx, arrived: arrived}, nil)
					results <- result{token, err}
				}()
			}
			close(start)
			for range workers {
				select {
				case <-arrived:
				case <-ctx.Done():
					t.Fatal("refresh cohort did not reach a cancellable wait")
				}
			}
			unblock()
			for range workers {
				got := <-results
				if status == 200 {
					if got.err != nil || got.token != strings.Repeat("c", 64) {
						t.Fatalf("shared refresh: %v", got.err)
					}
				} else if got.err != Unavailable {
					t.Fatalf("shared refresh failure: %v", got.err)
				}
			}
			if requests.Load() != 1 {
				t.Fatalf("one refresh cohort made %d requests", requests.Load())
			}
			if status != 200 {
				success.Store(true)
				if _, err := session.AccessToken(ctx, nil); err != nil || requests.Load() != 2 {
					t.Fatalf("failure poisoned the next refresh: %v", err)
				}
			}
			saved, err := store.Load()
			if err != nil || saved == nil || !sameSessionID(original.SessionID, saved.SessionID) || saved.Tokens.RefreshToken != strings.Repeat("d", 64) {
				t.Fatalf("refresh did not preserve login identity: %v", err)
			}
		})
	}
}

func TestSessionStatusAndLegacyIDMigration(t *testing.T) {
	var requests atomic.Int32
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(500) })
	saved := seedSession(t, store, false, false)
	email := "person@example.test"
	saved.Tokens.User.Email = &email
	if err := store.Save(saved); err != nil {
		t.Fatal(err)
	}
	user, err := session.Status()
	if err != nil || user == nil || requests.Load() != 0 {
		t.Fatalf("status made an unnecessary request: %v", err)
	}
	*user.Email = "changed@example.test"
	if user, err := session.Status(); err != nil || user.Email == nil || *user.Email != email {
		t.Fatalf("returned user aliases session state: %v", err)
	}
	if current, err := store.Load(); err != nil || current.SessionID != nil {
		t.Fatalf("status migrated a legacy session: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, token, generation, err := session.CredentialsWithGeneration(ctx, nil, nil)
	if err != nil || token != saved.Tokens.AccessToken || requests.Load() != 0 {
		t.Fatalf("legacy credentials: %v", err)
	}
	current, err := store.Load()
	if err != nil || current.SessionID == nil {
		t.Fatalf("legacy credentials did not publish an ID: %v", err)
	}
	if err := session.WithGeneration(generation, &saved.Tokens.User.ID, func() error { return nil }); err != nil {
		t.Fatalf("local migration invalidated its own operation: %v", err)
	}
}

func TestSessionTwoOwnersShareOneRefreshAndLegacyID(t *testing.T) {
	var requests atomic.Int32
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = io.WriteString(w, strings.ReplaceAll(strings.ReplaceAll(syntheticTokensJSON(), strings.Repeat("a", 64), strings.Repeat("c", 64)), strings.Repeat("b", 64), strings.Repeat("d", 64)))
	})
	seedSession(t, store, true, false)
	other := NewSession(session.api, NewFileSessionStorage(store.Directory(), NativeLayout))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var workers sync.WaitGroup
	results := make(chan error, 32)
	start := make(chan struct{})
	for i := range 32 {
		owner := session
		if i%2 != 0 {
			owner = other
		}
		workers.Go(func() {
			<-start
			_, token, err := owner.Credentials(ctx, nil, nil)
			if err == nil && token != strings.Repeat("c", 64) {
				err = Invalid
			}
			results <- err
		})
	}
	close(start)
	workers.Wait()
	for range 32 {
		if err := <-results; err != nil {
			t.Fatalf("shared store credentials: %v", err)
		}
	}
	if requests.Load() != 1 {
		t.Fatalf("two session owners made %d refreshes", requests.Load())
	}
	first, err := store.Load()
	if err != nil || first.SessionID == nil {
		t.Fatalf("legacy ID was not shared: %v", err)
	}
	if err := session.WithGeneration(session.state.generation, nil, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if second, err := store.Load(); err != nil || !sameSessionID(first.SessionID, second.SessionID) {
		t.Fatalf("another owner replaced the login ID: %v", err)
	}
}
