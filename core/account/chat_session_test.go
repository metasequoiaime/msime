package account

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"uuid"
)

func TestChatSessionPreflightKeepsOldAndCheckedOrdering(t *testing.T) {
	session, _ := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("unsigned request sent HTTP")
		w.WriteHeader(500)
	})
	ctx := context.Background()
	if _, err := session.Chat(ctx, nil, ""); err != Unauthorized {
		t.Fatal("old Chat must authenticate before validation", err)
	}
	if _, err := session.ChatChecked(ctx, nil, ""); err == nil || err.(Failure).Err != Invalid {
		t.Fatal("checked Chat must validate first", err)
	}
	messages := make([]ChatMessage, 16)
	for i := range messages {
		messages[i] = ChatMessage{Role: "user", Content: "x" + strings.Repeat("\t", maxChatReplyBytes-1)}
	}
	if _, err := session.ChatChecked(ctx, messages, "synthetic-model"); err == nil || err.(Failure).Code() != "account_too_large" {
		t.Fatal("checked Chat must measure encoded body before authentication", err)
	}
}

func TestChatSessionRefreshAndGenerationGuard(t *testing.T) {
	for _, operation := range []string{"models", "models-detailed", "chat", "checked"} {
		for _, mode := range []string{"refresh", "twice-unauthorized", "blocked", "same-user-relogin", "other-user-login"} {
			t.Run(operation+"/"+mode, func(t *testing.T) {
				var calls, refreshes atomic.Int32
				var storage *FileSessionStorage
				session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/v1/auth/refresh" {
						refreshes.Add(1)
						_, _ = io.WriteString(w, syntheticTokensJSON())
						return
					}
					wantMethod, wantPath := http.MethodPost, "/v1/chat/completions"
					if strings.HasPrefix(operation, "models") {
						wantMethod, wantPath = http.MethodGet, "/v1/models"
					}
					if r.Method != wantMethod || r.URL.Path != wantPath {
						t.Error("wrong chat request", r.Method, r.URL.Path)
						w.WriteHeader(500)
						return
					}
					call := calls.Add(1)
					if mode == "twice-unauthorized" || mode == "refresh" && call == 1 {
						w.WriteHeader(401)
						return
					}
					if mode == "blocked" {
						w.WriteHeader(403)
						_, _ = io.WriteString(w, `{"error":{"code":"blocked_content"}}`)
						return
					}
					if strings.HasSuffix(mode, "login") {
						saved := syntheticSavedSession(t)
						id := uuid.NewV4()
						saved.SessionID = &id
						if mode == "other-user-login" {
							saved.Tokens.User.ID = "other-synthetic-user"
						}
						if err := storage.Save(saved); err != nil {
							t.Error(err)
						}
					}
					if strings.HasPrefix(operation, "models") {
						_, _ = io.WriteString(w, syntheticChatModels)
					} else {
						_, _ = io.WriteString(w, syntheticChatReply)
					}
				})
				storage = store
				seedSession(t, store, false, true)
				var err error
				messages := []ChatMessage{{Role: "user", Content: "synthetic"}}
				switch operation {
				case "models":
					_, err = session.ChatModels(context.Background())
				case "models-detailed":
					_, err = session.ChatModelsDetailed(context.Background())
				case "chat":
					_, err = session.Chat(context.Background(), messages, "synthetic-model")
				case "checked":
					_, err = session.ChatChecked(context.Background(), messages, "synthetic-model")
				}
				if mode == "refresh" {
					if err != nil || calls.Load() != 2 || refreshes.Load() != 1 {
						t.Fatal("single refresh failed", err)
					}
					return
				}
				want := map[string]Error{"twice-unauthorized": Unauthorized, "blocked": BlockedContent, "same-user-relogin": Cancelled, "other-user-login": Cancelled}[mode]
				if operation == "models-detailed" || operation == "checked" {
					failure, ok := err.(Failure)
					if !ok || failure.Err != want {
						t.Fatal("detailed failure changed", err, want)
					}
				} else if err != want {
					t.Fatal("ordinary failure changed", err, want)
				}
				if mode == "twice-unauthorized" {
					if calls.Load() != 2 || refreshes.Load() != 1 {
						t.Fatal("401 retried more than once")
					}
				} else if calls.Load() != 1 || refreshes.Load() != 0 {
					t.Fatal("non-401 operation retried")
				}
			})
		}
	}
}
