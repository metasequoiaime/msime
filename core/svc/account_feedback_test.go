package svc

import (
	"bytes"
	"context"
	"image"
	"image/png"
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

func TestAccountFeedbackSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/feedback" {
			t.Errorf("unexpected feedback request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"id":"synthetic-feedback","status":"accepted"}`)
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"feedback","type":"bug","text":"合成反馈","platform":"macos","app_version":"1.2.3","edition":"full"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"id":"synthetic-feedback","status":"accepted"}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountFeedbackSendsOnlyValidatedFieldsAndImage(t *testing.T) {
	directory := t.TempDir()
	token := strings.Repeat("e", 64)
	if err := account.NewAnonymousSessionStorage(directory).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: token, RefreshToken: strings.Repeat("f", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-anonymous", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	screenshot := filepath.Join(t.TempDir(), "synthetic.png")
	if err := os.WriteFile(screenshot, picture.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		attempt := requests.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/v1/feedback" ||
			r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("Accept") != "application/json" {
			t.Error("unexpected feedback HTTP request")
		}
		form, err := r.MultipartReader()
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		payload, err := form.NextPart()
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		data, err := io.ReadAll(payload)
		if err != nil || payload.FormName() != "payload" || payload.Header.Get("Content-Type") != "application/json" ||
			string(data) != `{"type":"bug","text":"合成反馈","platform":"macos","app_version":"1.2.3","edition":"full","diagnostics":{"device":"合成 设备"}}` {
			t.Error("feedback payload was not normalized")
		}
		attachment, err := form.NextPart()
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		data, err = io.ReadAll(attachment)
		if err != nil || attachment.FormName() != "screenshots" || attachment.FileName() != "screenshot-1.png" ||
			attachment.Header.Get("Content-Type") != "image/png" || !bytes.Equal(data, picture.Bytes()) {
			t.Error("feedback image changed or was misidentified")
		}
		if _, err := form.NextPart(); err != io.EOF {
			t.Error("unexpected extra feedback part")
		}
		if attempt == 2 {
			w.Header().Set("Retry-After", "17")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, `{"id":"synthetic-feedback","status":"accepted"}`)
	})
	action := map[string]any{
		"operation": "feedback", "type": "bug", "text": "  合成反馈\n", "platform": "macos",
		"app_version": "1.2.3", "edition": "full",
		"diagnostics": map[string]string{"device": "合成\t设备", "extra": "合成丢弃字段"},
		"screenshots": []string{screenshot},
	}
	for _, want := range [][]byte{
		[]byte(`{"ok":true,"value":{"id":"synthetic-feedback","status":"accepted"}}`),
		Err("account_rate_limited", map[string]int{"retry_after_seconds": 17}),
		Err("account_too_large", nil),
	} {
		if requests.Load() == 2 {
			if err := os.Truncate(screenshot, account.MaxAvatarUploadBytes+1); err != nil {
				t.Fatal(err)
			}
		}
		params, err := sjson.Marshal(map[string]any{"directory": directory, "action": action})
		if err != nil {
			t.Fatal(err)
		}
		fallback := &accountRustRecorder{}
		response := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params},
			&Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
		if fallback.called || !bytes.Equal(response, want) {
			t.Fatalf("response=%s, want=%s, rust=%v", response, want, fallback.called)
		}
	}
	if requests.Load() != 2 {
		t.Fatalf("network requests=%d, want 2", requests.Load())
	}
}

func TestAccountFeedbackWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"/synthetic","action":{"operation":"feedback","type":"bug","text":"合成反馈","platform":"macos","app_version":"1.2.3","edition":"full"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountFeedbackWithoutNetworkRejectsInvalidActionBeforeRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"/synthetic","action":{"operation":"feedback","type":"bug","text":"","platform":"macos","app_version":"1.2.3","edition":"full"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountFeedbackLegacyDirectoryUsesGoSessionAndKeepsCurrentSession(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	seedPluginInstallAccount(t, legacy)
	var requests atomic.Int32
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected feedback token: %q", r.Header.Get("Authorization"))
		}
		_, _ = io.WriteString(w, `{"id":"synthetic-feedback","status":"accepted"}`)
	})
	fallback := &accountRustRecorder{}
	params := []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"feedback","type":"bug","text":"合成反馈","platform":"macos","app_version":"1.2.3","edition":"full"}}`)
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":{"id":"synthetic-feedback","status":"accepted"}}` || fallback.called || requests.Load() != 1 {
		t.Fatalf("response=%s rust=%v requests=%d", raw, fallback.called, requests.Load())
	}
	if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}

	currentToken := strings.Repeat("c", 64)
	if err := account.NewFileSessionStorage(directory, account.NativeLayout).Save(account.SavedSession{Tokens: account.Tokens{AccessToken: currentToken, RefreshToken: strings.Repeat("d", 64), TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "current-user"}}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	legacyAgain := t.TempDir()
	seedPluginInstallAccount(t, legacyAgain)
	network = pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+currentToken {
			t.Errorf("existing session was overwritten: %q", r.Header.Get("Authorization"))
		}
		_, _ = io.WriteString(w, `{"id":"synthetic-feedback","status":"accepted"}`)
	})
	params = []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacyAgain + `","action":{"operation":"feedback","type":"bug","text":"合成反馈","platform":"macos","app_version":"1.2.3","edition":"full"}}`)
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":{"id":"synthetic-feedback","status":"accepted"}}` || fallback.called {
		t.Fatalf("existing-session response=%s rust=%v", raw, fallback.called)
	}
}

func TestAccountFeedbackLegacyDirectoryWithoutNetworkValidatesInGo(t *testing.T) {
	for _, test := range []struct {
		name   string
		action string
		want   string
	}{
		{name: "valid", action: `{"operation":"feedback","type":"bug","text":"合成反馈","platform":"macos","app_version":"1.2.3","edition":"full"}`, want: `{"error":"account_unavailable","ok":false}`},
		{name: "invalid", action: `{"operation":"feedback","type":"bug","text":"","platform":"macos","app_version":"1.2.3","edition":"full"}`, want: `{"error":"account_invalid","ok":false}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			fallback := &accountRustRecorder{}
			legacy, directory := t.TempDir(), t.TempDir()
			params := []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":` + test.action + `}`)
			raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
			if string(raw) != test.want || fallback.called {
				t.Fatalf("response=%s want=%s rust=%v", raw, test.want, fallback.called)
			}
		})
	}
}
