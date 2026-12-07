package svc

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/base/sjson"
	"uuid"
)

func TestDiagnosticUploadSessionStoreUsesGo(t *testing.T) {
	logs := t.TempDir()
	input := filepath.Join(logs, "input.ndjson")
	if err := os.WriteFile(input, []byte(`{"t_ms":1,"kind":"key_down"}\n`), 0o600); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/users/me/diagnostics" {
			t.Errorf("unexpected diagnostics upload: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"id":"aaaaaaaaaaaaaaaaaaaaaaaa","mcp_url":"https://example.test/mcp","token":"msk_synthetic","expires_at":"2026-01-02T00:00:00Z"}`)
	})
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	store := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	if err := store.Save(account.SavedSession{
		SessionID:       &id,
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    900,
			User:         account.User{ID: "synthetic-user"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	params, err := sjson.Marshal(map[string]any{"session_store": uint64(7), "action": map[string]any{"operation": "diagnostics_upload", "platform": "macos", "app_version": "1.2.3", "ttl": "one_day", "bundle": map[string]any{"state_root": logs, "include": map[string]bool{"input_events": true}, "sources": map[string]string{"input_events": input}}}})
	if err != nil {
		t.Fatal(err)
	}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"id":"aaaaaaaa`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestDiagnosticUploadBuildsSanitizedPayloadAndBindsReceipt(t *testing.T) {
	directory, logs := t.TempDir(), t.TempDir()
	seedPluginInstallAccount(t, directory)
	input := filepath.Join(logs, "input.ndjson")
	events := `{"t_ms":2,"kind":"key_down"}
{"t_ms":3,"kind":"voice_success"}
{"t_ms":9223372036854775808,"kind":"key_up"}
`
	if err := os.WriteFile(input, []byte(events), 0o600); err != nil {
		t.Fatal(err)
	}
	crash := filepath.Join(logs, "crashes.ndjson")
	if err := os.WriteFile(crash, []byte(`{"at":"2026-01-01t00:00:00.123000z","message":"SyntheticException: synthetic private content","stack":"at Synthetic.frame"}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("a", 24)
	var calls atomic.Int32
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		attempt := calls.Add(1)
		body, err := io.ReadAll(r.Body)
		if err != nil || r.Method != http.MethodPost || r.URL.Path != "/v1/users/me/diagnostics" ||
			r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) ||
			string(body) != `{"app_version":"1.2.3","platform":"macos","sections":{"crash_logs":[{"at":"2026-01-01T00:00:00.123Z","message":"SyntheticException","stack":"at Synthetic.frame"}],"input_events":[{"kind":"key_down","t_ms":2}]},"ttl":"one_day"}` {
			t.Error("unexpected diagnostic upload")
		}
		if attempt == 2 {
			w.Header().Set("Retry-After", "17")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, `{"id":"`+id+`","mcp_url":"https://example.test/mcp","token":"msk_synthetic","expires_at":"2026-01-02T00:00:00Z"}`)
	})
	for _, tc := range []struct {
		ttl  string
		want []byte
	}{
		{"permanent", Err("account_invalid", nil)},
		{"one_day", []byte(`{"ok":true,"value":{"anonymous":false,"counts":{"config_snapshot":false,"crash_logs":{"dropped":0,"kept":1,"truncated":0},"input_events":{"dropped":2,"kept":1,"truncated":0}},"expires_at":"2026-01-02T00:00:00Z","id":"` + id + `","mcp_url":"https://example.test/mcp","token":"msk_synthetic","user_id":"synthetic-user"}}`)},
		{"one_day", Err("account_rate_limited", map[string]int{"retry_after_seconds": 17})},
	} {
		params, err := sjson.Marshal(map[string]any{
			"directory": directory,
			"action": map[string]any{
				"operation": "diagnostics_upload", "platform": "macos", "app_version": "1.2.3", "ttl": tc.ttl,
				"bundle": map[string]any{
					"state_root": logs,
					"include":    map[string]bool{"input_events": true, "crash_logs": true},
					"sources":    map[string]string{"input_events": input, "crash_logs": crash},
				},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params},
			&Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
		if fallback.called || !bytes.Equal(raw, tc.want) {
			t.Fatalf("unexpected diagnostics response: %s", raw)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("got %d requests, want 2", calls.Load())
	}
}

func TestDiagnosticUploadWithoutNetworkDoesNotCallRust(t *testing.T) {
	logs := t.TempDir()
	input := filepath.Join(logs, "input.ndjson")
	if err := os.WriteFile(input, []byte(`{"t_ms":1,"kind":"key_down"}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	params, err := sjson.Marshal(map[string]any{
		"directory": t.TempDir(),
		"action": map[string]any{
			"operation": "diagnostics_upload", "platform": "macos", "app_version": "1.2.3", "ttl": "one_day",
			"bundle": map[string]any{
				"state_root": logs,
				"include":    map[string]bool{"input_events": true},
				"sources":    map[string]string{"input_events": input},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestDiagnosticUploadLegacyDirectoryWithoutNetworkUsesGoValidation(t *testing.T) {
	logs := t.TempDir()
	input := filepath.Join(logs, "input.ndjson")
	if err := os.WriteFile(input, []byte(`{"t_ms":1,"kind":"key_down"}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	legacy, directory := t.TempDir(), t.TempDir()
	seedPluginInstallAccount(t, legacy)
	base := `{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"diagnostics_upload","platform":"macos","app_version":"1.2.3","ttl":"one_day","bundle":{"state_root":"` + logs + `","include":{"input_events":true},"sources":{"input_events":"` + input + `"}}}}`
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(base)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("valid response=%s rust=%v", raw, fallback.called)
	}
	if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}

	invalid := `{"directory":"` + t.TempDir() + `","legacy_directory":"` + t.TempDir() + `","action":{"operation":"diagnostics_upload","platform":"macos","app_version":"1.2.3","ttl":"permanent","bundle":{"state_root":"/synthetic/logs","include":{"input_events":true}}}}`
	fallback = &accountRustRecorder{}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(invalid)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s rust=%v", raw, fallback.called)
	}
}
