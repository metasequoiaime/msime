package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/base/sjson"
	"uuid"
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
				&Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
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
			raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
			if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
				t.Fatalf("response=%s, rust=%v", raw, fallback.called)
			}
		})
	}
}

func TestAccountSharedRequestsLegacyDirectoryWithoutNetworkUseGoValidation(t *testing.T) {
	for _, test := range []struct {
		name   string
		action map[string]any
	}{
		{name: "chat", action: map[string]any{"operation": "chat", "model": "fixture", "messages": []map[string]string{{"role": "user", "content": "合成内容"}}}},
		{name: "chat_models", action: map[string]any{"operation": "chat_models"}},
		{name: "translate", action: map[string]any{"operation": "translate", "texts": []string{"cat"}, "source_lang": "en", "target_lang": "zh"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			legacy, directory := t.TempDir(), t.TempDir()
			seedPluginInstallAccount(t, legacy)
			params, err := sjson.Marshal(map[string]any{"directory": directory, "legacy_directory": legacy, "action": test.action})
			if err != nil {
				t.Fatal(err)
			}
			fallback := &accountRustRecorder{}
			raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
			if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
				t.Fatalf("response=%s rust=%v", raw, fallback.called)
			}
			if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
				t.Fatalf("adopted session missing: %v", err)
			}
			if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
				t.Fatalf("legacy session remains: %v", err)
			}
		})
	}

	params, err := sjson.Marshal(map[string]any{
		"directory": t.TempDir(), "legacy_directory": t.TempDir(),
		"action": map[string]any{"operation": "translate", "texts": []string{"cat"}, "source_lang": "en", "target_lang": "zh", "timeout_ms": 500},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s rust=%v", raw, fallback.called)
	}
}

func TestAccountSharedRequestsSessionStoreUseGo(t *testing.T) {
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	store := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	if err := store.Save(account.SavedSession{SessionID: &id, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()), Tokens: account.Tokens{
		AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900,
		User: account.User{ID: "synthetic-user"},
	}}); err != nil {
		t.Fatal(err)
	}
	requests := []struct {
		name string
		body string
		path string
		want string
	}{
		{name: "chat", body: `{"messages":[{"role":"user","content":"合成内容"}],"model":"fixture","max_tokens":2048,"stream":false}`, path: "/v1/chat/completions", want: `{"ok":true,"value":{"content":"合成回复"}}`},
		{name: "chat_models", path: "/v1/models", want: `{"ok":true,"value":{"data":[{"id":"fixture"}],"defaultModel":"fixture"}}`},
		{name: "translate", body: `{"texts":["cat","dog"],"source_lang":"EN","target_lang":"ZH"}`, path: "/v1/translate", want: `{"ok":true,"value":{"translations":["猫",null]}}`},
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected shared authorization: %q", r.Header.Get("Authorization"))
		}
		if r.URL.Path == "/v1/chat/completions" || r.URL.Path == "/v1/translate" {
			body, readErr := io.ReadAll(r.Body)
			wantBody := requests[0].body
			if r.URL.Path == "/v1/translate" {
				wantBody = requests[2].body
			}
			if readErr != nil || string(body) != wantBody {
				t.Errorf("unexpected shared request: %s %s %q, err=%v", r.Method, r.URL.Path, body, readErr)
			}
		}
		switch r.URL.Path {
		case "/v1/chat/completions":
			_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"合成回复"}}]}`)
		case "/v1/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"fixture"}],"default_model":"fixture"}`)
		case "/v1/translate":
			_, _ = io.WriteString(w, `{"code":200,"data":[" 猫 ","dog"]}`)
		default:
			t.Errorf("unexpected shared path: %s", r.URL.Path)
		}
	})
	for _, tc := range requests {
		t.Run(tc.name, func(t *testing.T) {
			action := map[string]any{"operation": tc.name}
			if tc.name == "chat" {
				action["model"] = "fixture"
				action["messages"] = []map[string]string{{"role": "user", "content": "合成内容"}}
			}
			if tc.name == "translate" {
				action["texts"] = []string{"cat", "dog"}
				action["source_lang"] = "en"
				action["target_lang"] = "zh"
				action["timeout_ms"] = 2000
			}
			params, marshalErr := sjson.Marshal(map[string]any{"session_store": 7, "action": action})
			if marshalErr != nil {
				t.Fatal(marshalErr)
			}
			response := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
			if !bytes.Equal(response, []byte(tc.want)) || !rust.called("session_store") {
				t.Fatalf("response=%s, want=%s, rust=%v", response, tc.want, rust.calls)
			}
		})
	}
}
