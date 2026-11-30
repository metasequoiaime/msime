package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/base/sjson"
)

func TestAccountSharedRequestsUseSavedSessions(t *testing.T) {
	for _, tc := range []struct {
		name      string
		action    string
		path      string
		method    string
		body      string
		reply     string
		want      string
		anonymous bool
	}{
		{
			name: "chat", action: `{"operation":"chat","model":"fixture","messages":[{"role":"user","content":"合成内容"}]}`,
			path: "/v1/chat/completions", method: http.MethodPost,
			body:  `{"messages":[{"role":"user","content":"合成内容"}],"model":"fixture","max_tokens":2048,"stream":false}`,
			reply: `{"choices":[{"message":{"role":"assistant","content":"合成回复"}}]}`,
			want:  `{"ok":true,"value":{"content":"合成回复"}}`,
		},
		{
			name: "models", action: `{"operation":"chat_models"}`, anonymous: true,
			path: "/v1/models", method: http.MethodGet,
			reply: `{"data":[{"id":"fixture"}],"default_model":"fixture"}`,
			want:  `{"ok":true,"value":{"data":[{"id":"fixture"}],"defaultModel":"fixture"}}`,
		},
		{
			name: "translate", action: `{"operation":"translate","texts":["cat","dog"],"source_lang":"en","target_lang":"zh","timeout_ms":2000}`,
			path: "/v1/translate", method: http.MethodPost,
			body:  `{"texts":["cat","dog"],"source_lang":"EN","target_lang":"ZH"}`,
			reply: `{"code":200,"data":[" 猫 ","dog"]}`,
			want:  `{"ok":true,"value":{"translations":["猫",null]}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			directory := t.TempDir()
			token := strings.Repeat("a", 64)
			if !tc.anonymous {
				seedPluginInstallAccount(t, directory)
			}
			anonymousToken := strings.Repeat("e", 64)
			if err := account.NewAnonymousSessionStorage(directory).Save(account.SavedSession{
				Tokens: account.Tokens{
					AccessToken: anonymousToken, RefreshToken: strings.Repeat("f", 64), TokenType: "Bearer", ExpiresIn: 3600,
					User: account.User{ID: "synthetic-anonymous", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
				},
				ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
			}); err != nil {
				t.Fatal(err)
			}
			if tc.anonymous {
				token = anonymousToken
			}
			network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil || string(body) != tc.body || r.Method != tc.method || r.URL.Path != tc.path ||
					r.Header.Get("Authorization") != "Bearer "+token {
					t.Errorf("unexpected shared request: %s %s %q, err=%v", r.Method, r.URL.Path, body, err)
				}
				_, _ = io.WriteString(w, tc.reply)
			})
			params, err := sjson.Marshal(map[string]any{"directory": directory, "action": json.RawMessage(tc.action)})
			if err != nil {
				t.Fatal(err)
			}
			fallback := &accountRustRecorder{}
			response := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params},
				&Deps{Network: network, Rust: fallback})
			if fallback.called || !bytes.Equal(response, []byte(tc.want)) {
				t.Fatalf("response=%s, want=%s, rust=%v", response, tc.want, fallback.called)
			}
		})
	}
}

func TestAccountSharedRequestsWithoutNetworkDoNotCallRust(t *testing.T) {
	for _, action := range []string{
		`{"operation":"chat","model":"fixture","messages":[{"role":"user","content":"合成内容"}]}`,
		`{"operation":"chat_models"}`,
		`{"operation":"translate","texts":["cat"],"source_lang":"en","target_lang":"zh"}`,
	} {
		t.Run(action, func(t *testing.T) {
			params, err := sjson.Marshal(map[string]any{"directory": t.TempDir(), "action": json.RawMessage(action)})
			if err != nil {
				t.Fatal(err)
			}
			fallback := &accountRustRecorder{}
			raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback})
			if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
				t.Fatalf("response=%s, rust=%v", raw, fallback.called)
			}
		})
	}
}
