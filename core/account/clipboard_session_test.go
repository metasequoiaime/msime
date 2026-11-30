package account

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"
)

func TestClipboardManagementSessionRefreshAndLoginGuard(t *testing.T) {
	id := strings.Repeat("b", 64)
	operations := []struct {
		name string
		run  func(context.Context, *Session) error
	}{
		{"enabled", func(ctx context.Context, s *Session) error { return s.SetClipboardEnabled(ctx, false) }},
		{"delete-one", func(ctx context.Context, s *Session) error { return s.DeleteClipboard(ctx, &id) }},
		{"delete-all", func(ctx context.Context, s *Session) error { return s.DeleteClipboard(ctx, nil) }},
		{"pin", func(ctx context.Context, s *Session) error { return s.PinClipboard(ctx, id, false) }},
		{"retention", func(ctx context.Context, s *Session) error { return s.SetClipboardRetention(ctx, 0) }},
	}
	for _, operation := range operations {
		for _, mode := range []string{"refresh", "twice-unauthorized", "conflict", "same-user-relogin", "other-user-login"} {
			t.Run(operation.name+"/"+mode, func(t *testing.T) {
				var calls, refresh atomic.Int32
				var storage *FileSessionStorage
				session, actualStorage := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/v1/auth/refresh" {
						refresh.Add(1)
						_, _ = io.WriteString(w, syntheticTokensJSON())
						return
					}
					count := calls.Add(1)
					switch mode {
					case "refresh", "twice-unauthorized":
						if count == 1 || mode == "twice-unauthorized" {
							w.WriteHeader(401)
							return
						}
					case "conflict":
						w.WriteHeader(409)
						return
					case "same-user-relogin", "other-user-login":
						saved := syntheticSavedSession(t)
						newID := uuid.NewV4()
						saved.SessionID = &newID
						if mode == "other-user-login" {
							saved.Tokens.User.ID = "other-synthetic-user"
						}
						if err := storage.Save(saved); err != nil {
							t.Error(err)
						}
					}
					w.WriteHeader(204)
				})
				storage = actualStorage
				seedSession(t, storage, false, true)
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				err := operation.run(ctx, session)
				want := error(nil)
				wantCalls, wantRefresh := int32(1), int32(0)
				switch mode {
				case "refresh":
					wantCalls, wantRefresh = 2, 1
				case "twice-unauthorized":
					want, wantCalls, wantRefresh = Unauthorized, 2, 1
				case "conflict":
					want = Conflict
				case "same-user-relogin", "other-user-login":
					want = Cancelled
				}
				if err != want || calls.Load() != wantCalls || refresh.Load() != wantRefresh {
					t.Fatalf("result=%v calls=%d refresh=%d", err, calls.Load(), refresh.Load())
				}
			})
		}
	}
}

func TestClipboardManagementAuthenticationPrecedesValidation(t *testing.T) {
	var calls atomic.Int32
	session, storage := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(500) })
	id := "invalid"
	operations := []func(context.Context, *Session) error{
		func(ctx context.Context, s *Session) error { return s.DeleteClipboard(ctx, &id) },
		func(ctx context.Context, s *Session) error { return s.PinClipboard(ctx, id, false) },
		func(ctx context.Context, s *Session) error { return s.SetClipboardRetention(ctx, 2) },
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, operation := range operations {
		if err := operation(ctx, session); err != Unauthorized {
			t.Fatal("unsigned operation changed error ordering", err)
		}
	}
	seedSession(t, storage, false, true)
	for _, operation := range operations {
		if err := operation(ctx, session); err != Invalid {
			t.Fatal("signed invalid operation was not rejected", err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid clipboard management performed HTTP")
	}
}
