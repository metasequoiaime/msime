package svc

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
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

func TestVoiceContributionUsesAnonymousAccountAndWAVDuration(t *testing.T) {
	directory := t.TempDir()
	seedPluginInstallAccount(t, directory)
	wav := credentialSilentWAV()
	token, id := strings.Repeat("e", 64), strings.Repeat("a", 64)
	var calls atomic.Int32
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/v1/voice/contributions" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("unexpected contribution request")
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
		body, err := io.ReadAll(payload)
		if err != nil || payload.FormName() != "payload" || payload.Header.Get("Content-Type") != "application/json" ||
			string(body) != `{"language":"zh-CN","provider":"synthetic","duration_ms":1000,"transcript":"合成文本","app_version":"1.2.3"}` {
			t.Error("unexpected contribution payload")
		}
		audio, err := form.NextPart()
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		body, err = io.ReadAll(audio)
		if err != nil || audio.FormName() != "audio" || audio.FileName() != "voice.wav" ||
			audio.Header.Get("Content-Type") != "audio/wav" || !bytes.Equal(body, wav) {
			t.Error("unexpected contribution audio")
		}
		if _, err := form.NextPart(); err != io.EOF {
			t.Error("unexpected extra contribution part")
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"`+id+`"}`)
	})
	call := func(audio []byte, want []byte) {
		t.Helper()
		params, err := sjson.Marshal(map[string]any{
			"directory": directory,
			"action": map[string]string{
				"operation": "voice_contribution", "language": "zh-CN", "provider": "synthetic",
				"transcript": " 合成文本 ", "app_version": "1.2.3", "audio": base64.StdEncoding.EncodeToString(audio),
			},
		})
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
	call(wav, Err("account_unauthorized", nil))
	if err := account.NewAnonymousSessionStorage(directory).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: token, RefreshToken: strings.Repeat("f", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-anonymous", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	call(wav[:len(wav)-1], Err("account_invalid", nil))
	call(wav, OK(map[string]any{"duration_ms": 1000, "id": id}))
	if calls.Load() != 1 {
		t.Fatalf("calls=%d, want 1", calls.Load())
	}
}

func TestVoiceContributionSessionStoreUsesGo(t *testing.T) {
	wav := credentialSilentWAV()
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/voice/contributions" {
			t.Errorf("unexpected contribution request: %s %s", r.Method, r.URL.RequestURI())
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`)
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
	params, err := sjson.Marshal(map[string]any{"session_store": uint64(7), "action": map[string]string{"operation": "voice_contribution", "language": "zh-CN", "provider": "synthetic", "transcript": "合成文本", "app_version": "1.2.3", "audio": base64.StdEncoding.EncodeToString(wav)}})
	if err != nil {
		t.Fatal(err)
	}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"id":"aaaaaaaa`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestVoiceContributionWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	params, err := sjson.Marshal(map[string]any{
		"directory": "/synthetic",
		"action": map[string]string{
			"operation": "voice_contribution", "language": "zh-CN", "provider": "synthetic",
			"transcript": "合成文本", "app_version": "1.2.3", "audio": base64.StdEncoding.EncodeToString(credentialSilentWAV()),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestVoiceContributionWithoutNetworkRejectsInvalidAudioBeforeRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"/synthetic","action":{"operation":"voice_contribution","language":"zh-CN","provider":"synthetic","transcript":"合成文本","app_version":"1.2.3","audio":"bad"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestVoiceContributionLegacyDirectoryWithoutNetworkUsesGoValidation(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	seedPluginInstallAccount(t, legacy)
	params := fmt.Appendf(nil, `{"directory":%q,"legacy_directory":%q,"action":{"operation":"voice_contribution","language":"zh-CN","provider":"synthetic","transcript":"合成文本","app_version":"1.2.3","audio":%q}}`, directory, legacy, base64.StdEncoding.EncodeToString(credentialSilentWAV()))
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("valid response=%s rust=%v", raw, fallback.called)
	}
	if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}

	invalid := fmt.Appendf(nil, `{"directory":%q,"legacy_directory":%q,"action":{"operation":"voice_contribution","language":"zh-CN","provider":"synthetic","transcript":"合成文本","app_version":"1.2.3","audio":"bad"}}`, t.TempDir(), t.TempDir())
	fallback = &accountRustRecorder{}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: invalid}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s rust=%v", raw, fallback.called)
	}
}

func TestVoiceContributionLegacyDirectoryWithNetworkUsesGo(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	seedPluginInstallAccount(t, legacy)
	token := strings.Repeat("e", 64)
	if err := account.NewAnonymousSessionStorage(directory).Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: token, RefreshToken: strings.Repeat("f", 64), TokenType: "Bearer", ExpiresIn: 3600,
		User: account.User{ID: "synthetic-anonymous"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/voice/contributions" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Errorf("unexpected contribution request: %s %s", r.Method, r.URL.RequestURI())
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"`+strings.Repeat("a", 64)+`"}`)
	})
	params, err := sjson.Marshal(map[string]any{
		"directory": directory, "legacy_directory": legacy,
		"action": map[string]string{
			"operation": "voice_contribution", "language": "zh-CN", "provider": "synthetic",
			"transcript": "合成文本", "app_version": "1.2.3", "audio": base64.StdEncoding.EncodeToString(credentialSilentWAV()),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	response := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !bytes.Contains(response, []byte(`"ok":true`)) || !bytes.Contains(response, []byte(strings.Repeat("a", 64))) {
		t.Fatalf("response=%s, rust=%v", response, fallback.called)
	}
	if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}
