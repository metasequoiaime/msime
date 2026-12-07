package svc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/netx"
	"msime/core/prefs"
	"msime/core/wire"
	"uuid"
)

func TestAccountProvidersSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/auth/providers" {
			t.Errorf("unexpected providers request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"providers":{"email":true,"google":false}}`)
	})
	rust := &communityStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"providers"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"email":true,"phone":false,"apple":false,"google":false,"huawei":false,"apple_web":false}}` || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountPreferencesSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/users/me/preferences/schema":
			_, _ = io.WriteString(w, `{"fields":{"input.learning":{"type":"boolean"}},"maximum_bytes":1048576,"update_mode":"replace","revision_required":true}`)
		case "/v1/users/me/preferences":
			_, _ = io.WriteString(w, `{"revision":7,"settings":{"input.learning":true}}`)
		default:
			t.Errorf("unexpected preference request: %s", r.URL.Path)
		}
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
	for _, action := range []string{"preferences_schema", "preferences_load"} {
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"` + action + `"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
		if !json.Valid(raw) || strings.Contains(string(raw), `"error"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
			t.Fatalf("action=%s response=%s calls=%v", action, raw, rust.calls)
		}
	}
}

func TestAccountProfileSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me" {
			t.Errorf("unexpected profile request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"user":{"id":"synthetic-user","display_name":"服务器昵称","created_at":"2026-01-01T00:00:00Z"},"identities":[{"provider":"email","subject":"synthetic@example.test"}]}`)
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"profile"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !json.Valid(raw) || strings.Contains(string(raw), `"error"`) || !strings.Contains(string(raw), `服务器昵称`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountRenameSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "PATCH /v1/users/me":
			_, _ = io.WriteString(w, `{}`)
		case "GET /v1/users/me":
			_, _ = io.WriteString(w, `{"user":{"id":"synthetic-user","display_name":"新昵称","created_at":"2026-01-01T00:00:00Z"},"identities":[{"provider":"email","subject":"synthetic@example.test"}]}`)
		default:
			t.Errorf("unexpected rename request: %s %s", r.Method, r.URL.RequestURI())
		}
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"rename","display_name":"新昵称"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !json.Valid(raw) || strings.Contains(string(raw), `"error"`) || !strings.Contains(string(raw), `新昵称`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountRemoveAvatarSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "DELETE /v1/users/me/avatar":
			_, _ = io.WriteString(w, `{}`)
		case "GET /v1/users/me":
			_, _ = io.WriteString(w, `{"user":{"id":"synthetic-user","display_name":"合成用户","created_at":"2026-01-01T00:00:00Z"},"identities":[]}`)
		default:
			t.Errorf("unexpected avatar request: %s %s", r.Method, r.URL.RequestURI())
		}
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"remove_avatar"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !json.Valid(raw) || strings.Contains(string(raw), `"error"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountStatusUsesDirectorySessionInGo(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"status"}}`),
	}, &Deps{Network: network})
	if string(raw) != `{"ok":true,"value":{"user":null}}` {
		t.Fatalf("response=%s", raw)
	}
}

func TestAccountStatusWithoutNetworkDoesNotUseRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"status"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":{"user":null}}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountLegacyStatusUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user", DisplayName: "Synthetic User", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"status"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"id":"synthetic-user"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

func TestAccountLegacyForgetUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"forget"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":null}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("adopted session remains: %v", err)
	}
}

func TestAccountLegacyProfileUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/users/me" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected profile request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"user":{"id":"synthetic-user","display_name":"服务器昵称","created_at":"2026-01-01T00:00:00Z"},"identities":[{"provider":"email","subject":"synthetic@example.test"}]}`))
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"profile"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"id":"synthetic-user"`) || !strings.Contains(string(raw), `服务器昵称`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

func TestAccountLegacyProvidersUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/auth/providers" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected providers request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"providers":{"email":true,"google":false}}`))
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"providers"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"email":true`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

func TestAccountLegacyPreferenceSchemaUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/users/me/preferences/schema" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected preference schema request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"fields":{"input.learning":{"type":"boolean"}},"maximum_bytes":1048576,"update_mode":"replace","revision_required":true}`))
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"preferences_schema"}}`)}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"maximumBytes":1048576`) || !strings.Contains(string(raw), `"input.learning"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

func TestAccountLegacyPreferencesLoadUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{Tokens: account.Tokens{AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600, User: account.User{ID: "synthetic-user", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"}}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/users/me/preferences" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected preferences request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"revision":7,"settings":{"input.learning":true}}`))
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"preferences_load"}}`)}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"revision":7`) || !strings.Contains(string(raw), `"input.learning":true`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

func TestAccountLegacyPreferencesUploadUsesGoAfterAdoption(t *testing.T) {
	legacy, directory, preferencesDirectory := t.TempDir(), t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{Tokens: account.Tokens{AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600, User: account.User{ID: "synthetic-user", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"}}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	var puts int
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/v1/users/me/preferences/schema":
			_, _ = w.Write([]byte(`{"fields":{"input.learning":{"type":"boolean"},"input.schema":{"type":"string"}},"maximum_bytes":1048576,"update_mode":"replace","revision_required":true}`))
		case r.Method == "GET" && r.URL.Path == "/v1/users/me/preferences":
			_, _ = w.Write([]byte(`{"revision":7,"settings":{"input.learning":false,"input.schema":"quanpin"}}`))
		case r.Method == "PUT" && r.URL.Path == "/v1/users/me/preferences":
			puts++
			_, _ = w.Write([]byte(`{"revision":8,"settings":{"input.learning":true,"input.schema":"quanpin"}}`))
		default:
			t.Errorf("unexpected preferences upload request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
		}
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"preferences_upload","preferences_directory":"` + preferencesDirectory + `"}}`)}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || puts != 1 || !json.Valid(raw) || !strings.Contains(string(raw), `"revision":8`) {
		t.Fatalf("response=%s, puts=%d, rust=%v", raw, puts, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

func TestAccountLegacyLogoutUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/auth/logout" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected logout request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusNoContent)
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"logout","all":true}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":null}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("logout retained adopted session: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

func TestAccountLogoutWithoutNetworkClearsLocalSessionAndDoesNotCallRust(t *testing.T) {
	directory := t.TempDir()
	if err := account.NewFileSessionStorage(directory, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","action":{"operation":"logout","all":true}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if saved, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil || saved != nil {
		t.Fatalf("local session retained: %#v, err=%v", saved, err)
	}
}

func TestAccountLegacyLogoutWithoutNetworkUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"logout","all":true}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s rust=%v", raw, fallback.called)
	}
	if saved, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil || saved != nil {
		t.Fatalf("local session retained: %#v, err=%v", saved, err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}

	fallback = &accountRustRecorder{}
	raw = accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","legacy_directory":"` + t.TempDir() + `","action":{"operation":"logout"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s rust=%v", raw, fallback.called)
	}
}

func TestAccountDeleteClearsSessionEvenWhenVoiceCleanupIsRateLimited(t *testing.T) {
	directory := t.TempDir()
	if err := account.NewFileSessionStorage(directory, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	if err := account.NewAnonymousSessionStorage(directory).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("e", 64), RefreshToken: strings.Repeat("f", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-anonymous"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Error("unexpected delete request method")
		}
		switch r.URL.Path {
		case "/v1/users/me":
			if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
				t.Error("account deletion used the wrong session")
			}
			w.WriteHeader(http.StatusNoContent)
		case "/v1/users/me/data":
			if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("e", 64) {
				t.Error("voice cleanup used the wrong session")
			}
			if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); !os.IsNotExist(err) {
				t.Error("voice cleanup started before the login session was cleared")
			}
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			t.Errorf("unexpected delete request path: %s", r.URL.Path)
		}
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"delete"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":{"voice_samples":{"error":"account_rate_limited","ok":false,"retry_after_seconds":60}}}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("session remains after account deletion: %v", err)
	}
}

func TestAccountGoogleLoginUsesGoHostBrowser(t *testing.T) {
	directory := t.TempDir()
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		var fields map[string]string
		if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
			t.Fatal(err)
		}
		switch r.URL.Path {
		case "/v1/auth/challenges":
			if fields["provider"] != "google" || fields["purpose"] != "login" || fields["target"] == "" {
				t.Errorf("unexpected Google challenge: %#v", fields)
			}
			_, _ = io.WriteString(w, `{"challenge_id":"synthetic-challenge","expires_in":300,"authorization_url":"https://accounts.google.com/o/oauth2/v2/auth?redirect_uri=`+url.QueryEscape(fields["target"])+`&state=synthetic-state"}`)
		case "/v1/auth/login":
			if fields["challenge_id"] != "synthetic-challenge" || fields["credential"] != "4/0Asynthetic-code" {
				t.Errorf("unexpected Google login: %#v", fields)
			}
			_, _ = io.WriteString(w, `{"access_token":"`+strings.Repeat("a", 64)+`","refresh_token":"`+strings.Repeat("b", 64)+`","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-user","display_name":"Synthetic User","created_at":"2026-01-01T00:00:00Z"}}`)
		default:
			t.Errorf("unexpected Google request: %s", r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	fallback := &accountRustRecorder{}
	core := wire.New(wire.Options{})
	defer core.Close()
	if _, err := core.Call(context.Background(), "host.serve", []byte(`{"ops":["open_url"]}`)); err != nil {
		t.Fatal(err)
	}
	hostErr := make(chan error, 1)
	go func() {
		raw, err := core.Call(context.Background(), "events.poll", []byte(`{"after":0,"max":64,"wait_ms":5000}`))
		if err != nil {
			hostErr <- err
			return
		}
		envelope, err := wire.ParseEnvelope(raw)
		if err != nil {
			hostErr <- err
			return
		}
		var poll wire.Poll
		if err := json.Unmarshal(envelope.Value, &poll); err != nil || len(poll.Events) != 1 {
			hostErr <- fmt.Errorf("host events = %s", envelope.Value)
			return
		}
		var call struct {
			Call uint64 `json:"call"`
			Op   string `json:"op"`
			Data struct {
				URL string `json:"url"`
			} `json:"data"`
		}
		if err := json.Unmarshal(poll.Events[0].Data, &call); err != nil || call.Op != "open_url" {
			hostErr <- fmt.Errorf("host event = %s", poll.Events[0].Data)
			return
		}
		parsed, err := url.Parse(call.Data.URL)
		if err != nil {
			hostErr <- err
			return
		}
		target := parsed.Query().Get("redirect_uri")
		state := parsed.Query().Get("state")
		callback := strings.TrimSuffix(target, "/callback") + "/callback?state=" + url.QueryEscape(state) + "&code=" + url.QueryEscape("4/0Asynthetic-code")
		response, err := http.Get(callback)
		if err != nil {
			hostErr <- err
			return
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK {
			hostErr <- fmt.Errorf("callback status = %d", response.StatusCode)
			return
		}
		reply, err := json.Marshal(map[string]any{"call": call.Call, "result": nil})
		if err == nil {
			_, err = core.Call(context.Background(), "host.reply", reply)
		}
		hostErr <- err
	}()
	raw := accountRequestCallWithHost(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"google_login"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback}, core)
	if err := <-hostErr; err != nil {
		t.Fatal(err)
	}
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"id":"synthetic-user"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountLegacyDeleteUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/v1/users/me" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected legacy delete request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusNoContent)
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"delete"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":{"voice_samples":{"ok":true}}}` || fallback.called {
		t.Fatalf("legacy response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("adopted session remains after account deletion: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains after account deletion: %v", err)
	}
}

func TestAccountLegacyRenameUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user", DisplayName: "旧昵称", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	var patch, profile int
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		switch {
		case r.Method == "PATCH" && r.URL.Path == "/v1/users/me":
			patch++
			_, _ = w.Write([]byte(`{}`))
		case r.Method == "GET" && r.URL.Path == "/v1/users/me":
			profile++
			_, _ = w.Write([]byte(`{"user":{"id":"synthetic-user","display_name":"新昵称","created_at":"2026-01-01T00:00:00Z"},"identities":[{"provider":"email","subject":"synthetic@example.test"}]}`))
		default:
			t.Errorf("unexpected rename request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
		}
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"rename","display_name":"新昵称"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || patch != 1 || profile != 1 || !json.Valid(raw) || !strings.Contains(string(raw), `新昵称`) {
		t.Fatalf("response=%s, patch=%d, profile=%d, rust=%v", raw, patch, profile, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

func TestAccountLegacyRemoveAvatarUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z", AvatarURL: stringPtr("https://media.msime.app/avatar/synthetic")},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	var deletes, profiles int
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		switch {
		case r.Method == "DELETE" && r.URL.Path == "/v1/users/me/avatar":
			deletes++
			w.WriteHeader(http.StatusNoContent)
		case r.Method == "GET" && r.URL.Path == "/v1/users/me":
			profiles++
			_, _ = w.Write([]byte(`{"user":{"id":"synthetic-user","display_name":"合成用户","created_at":"2026-01-01T00:00:00Z"},"identities":[]}`))
		default:
			t.Errorf("unexpected remove-avatar request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
		}
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"remove_avatar"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || deletes != 1 || profiles != 1 || !json.Valid(raw) || !strings.Contains(string(raw), `"id":"synthetic-user"`) {
		t.Fatalf("response=%s, deletes=%d, profiles=%d, rust=%v", raw, deletes, profiles, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

func TestAccountLegacyGoogleCancelUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("google_cancel unexpectedly contacted backend: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(500)
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"google_cancel"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":null}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

func TestAccountLegacyGoogleCancelWithoutNetworkUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"google_cancel"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":null}` || fallback.called {
		t.Fatalf("response=%s rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}

	fallback = &accountRustRecorder{}
	raw = accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","legacy_directory":"` + t.TempDir() + `","action":{"operation":"google_cancel","extra":true}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s rust=%v", raw, fallback.called)
	}
}

func TestAccountLegacyAppleChallengeUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/auth/challenges" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected Apple challenge request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"challenge_id":"synthetic-apple-challenge","expires_in":300,"nonce":"synthetic-nonce"}`))
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"apple_challenge"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"challengeId":"synthetic-apple-challenge"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

func TestAccountLegacyGoogleChallengeUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/auth/challenges" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected Google challenge request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"challenge_id":"synthetic-google-challenge","expires_in":300,"nonce":"synthetic-nonce"}`))
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"google_challenge"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"challengeId":"synthetic-google-challenge"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}
}

func TestAccountLegacyGoogleCodeLoginUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    3600,
			User:         account.User{ID: "legacy-user", DisplayName: "旧合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/auth/login" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected Google login request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"access_token":"` + strings.Repeat("c", 64) + `","refresh_token":"` + strings.Repeat("d", 64) + `","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-user","display_name":"合成用户","created_at":"2026-01-01T00:00:00Z"}}`))
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"google_code_login","challenge_id":"synthetic-challenge","code":"synthetic-code"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"id":"synthetic-user"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("new session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); err == nil {
		t.Fatal("legacy session unexpectedly remains")
	}
}

func TestAccountLegacyGoogleTokenLoginUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    3600,
			User:         account.User{ID: "legacy-user", DisplayName: "旧合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/auth/login" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected Google token login request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"access_token":"` + strings.Repeat("c", 64) + `","refresh_token":"` + strings.Repeat("d", 64) + `","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-user","display_name":"合成用户","created_at":"2026-01-01T00:00:00Z"}}`))
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"google_token_login","challenge_id":"synthetic-challenge","id_token":"header.payload.signature"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"id":"synthetic-user"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("new session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); err == nil {
		t.Fatal("legacy session unexpectedly remains")
	}
}

func TestAccountLegacyAppleLoginUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    3600,
			User:         account.User{ID: "legacy-user", DisplayName: "旧合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/auth/login" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected Apple login request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"access_token":"` + strings.Repeat("c", 64) + `","refresh_token":"` + strings.Repeat("d", 64) + `","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-user","display_name":"合成用户","created_at":"2026-01-01T00:00:00Z"}}`))
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"apple_login","challenge_id":"synthetic-challenge","identity_token":"synthetic-identity-token"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"id":"synthetic-user"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("new session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); err == nil {
		t.Fatal("legacy session unexpectedly remains")
	}
}

func TestAccountLegacyRequestCodeUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    3600,
			User:         account.User{ID: "legacy-user", DisplayName: "旧合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/auth/challenges" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected request-code request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"challenge_id":"synthetic-challenge","expires_in":300}`))
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"request_code","provider":"email","target":"person@example.test"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"challengeId":"synthetic-challenge"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("new session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); err == nil {
		t.Fatal("legacy session unexpectedly remains")
	}
}

func TestAccountLegacyLoginUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    3600,
			User:         account.User{ID: "legacy-user", DisplayName: "旧合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/auth/login" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected login request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"access_token":"` + strings.Repeat("c", 64) + `","refresh_token":"` + strings.Repeat("d", 64) + `","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-user","display_name":"合成用户","created_at":"2026-01-01T00:00:00Z"}}`))
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"login","challenge_id":"synthetic-challenge","code":"123456"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"id":"synthetic-user"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("new session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); err == nil {
		t.Fatal("legacy session unexpectedly remains")
	}
}

func TestAccountLegacyAppleWebStartUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    3600,
			User:         account.User{ID: "legacy-user", DisplayName: "旧合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/auth/apple/web" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected Apple web start request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"authorization_url":"https://appleid.apple.com/auth/authorize?state=synthetic-state","expires_in":300}`))
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"apple_web_start","app":"app.msime.android"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"authorizationUrl":"https://appleid.apple.com/auth/authorize?state=synthetic-state"`) || !strings.Contains(string(raw), `"codeVerifier":"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("new session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); err == nil {
		t.Fatal("legacy session unexpectedly remains")
	}
}

func TestAccountLegacyAppleWebLoginUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    3600,
			User:         account.User{ID: "legacy-user", DisplayName: "旧合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/auth/apple/web/login" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected Apple web login request: method=%s path=%s authorization=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"access_token":"` + strings.Repeat("c", 64) + `","refresh_token":"` + strings.Repeat("d", 64) + `","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-user","display_name":"合成用户","created_at":"2026-01-01T00:00:00Z"}}`))
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"apple_web_login","grant":"` + strings.Repeat("g", 42) + `A","code_verifier":"` + strings.Repeat("b", 43) + `"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"id":"synthetic-user"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("new session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); err == nil {
		t.Fatal("legacy session unexpectedly remains")
	}
}

func TestAccountLegacyAvatarUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    3600,
			User:         account.User{ID: "legacy-user", DisplayName: "旧合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	network := netx.NewService(netx.Options{})
	defer network.Close()
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"avatar"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("new session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); err == nil {
		t.Fatal("legacy session unexpectedly remains")
	}
}

func TestAccountLegacyUploadAvatarUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    3600,
			User:         account.User{ID: "legacy-user", DisplayName: "旧合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	imagePath := filepath.Join(t.TempDir(), "synthetic.png")
	if err := os.WriteFile(imagePath, []byte("\x89PNG\r\n\x1a\nsynthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/users/me/avatar":
			body, _ := io.ReadAll(r.Body)
			if r.Method != http.MethodPut || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) || r.Header.Get("Content-Type") != "image/png" || string(body) != "\x89PNG\r\n\x1a\nsynthetic" {
				t.Errorf("unexpected avatar upload request: method=%s authorization=%q content-type=%q body=%q", r.Method, r.Header.Get("Authorization"), r.Header.Get("Content-Type"), body)
			}
			w.WriteHeader(http.StatusNoContent)
		case "/v1/users/me":
			if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
				t.Errorf("unexpected profile request: method=%s authorization=%q", r.Method, r.Header.Get("Authorization"))
			}
			_, _ = w.Write([]byte(`{"user":{"id":"legacy-user","display_name":"旧合成用户","created_at":"2026-01-01T00:00:00Z","avatar_url":"https://media.msime.app/avatar"},"identities":[]}`))
		default:
			t.Errorf("unexpected upload avatar path: %s", r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"upload_avatar","path":"` + imagePath + `"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"id":"legacy-user"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("new session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); err == nil {
		t.Fatal("legacy session unexpectedly remains")
	}
}

func TestAccountUploadAvatarWithoutNetworkValidatesLocallyAndDoesNotCallRust(t *testing.T) {
	imagePath := filepath.Join(t.TempDir(), "synthetic.png")
	if err := os.WriteFile(imagePath, []byte("\x89PNG\r\n\x1a\nsynthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"upload_avatar","path":"` + imagePath + `"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountLegacyUploadAvatarWithoutNetworkUsesGoValidation(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
		User: account.User{ID: "synthetic-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	imagePath := filepath.Join(t.TempDir(), "synthetic.png")
	if err := os.WriteFile(imagePath, []byte("\x89PNG\r\n\x1a\nsynthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"upload_avatar","path":"` + imagePath + `"}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("valid response=%s rust=%v", raw, fallback.called)
	}
	if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}

	fallback = &accountRustRecorder{}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","legacy_directory":"` + t.TempDir() + `","action":{"operation":"upload_avatar","path":"relative.png"}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s rust=%v", raw, fallback.called)
	}
}

func TestAccountForgetWithoutNetworkDoesNotUseRust(t *testing.T) {
	directory := t.TempDir()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","action":{"operation":"forget"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":null}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountReadOnlyAndLifecycleActionsValidateInGo(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	directory := t.TempDir()
	for _, params := range []string{
		`{"directory":"` + directory + `","action":{"operation":"request_code","provider":"unknown","target":"x"}}`,
		`{"directory":"` + directory + `","action":{"operation":"login","challenge_id":"c","code":"short"}}`,
		`{"directory":"` + directory + `","action":{"operation":"logout"}}`,
	} {
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(params)}, &Deps{Network: network})
		if string(raw) != `{"error":"account_invalid","ok":false}` {
			t.Fatalf("params=%s response=%s", params, raw)
		}
	}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","action":{"operation":"forget"}}`)}, &Deps{Network: network})
	if string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("forget response=%s", raw)
	}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","action":{"operation":"rename","display_name":" bad "}}`)}, &Deps{Network: network})
	if string(raw) != `{"error":"account_invalid","ok":false}` {
		t.Fatalf("rename response=%s", raw)
	}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","action":{"operation":"avatar"}}`)}, &Deps{Network: network})
	if string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("avatar response=%s", raw)
	}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","action":{"operation":"upload_avatar","path":"relative.png"}}`)}, &Deps{Network: network})
	if string(raw) != `{"error":"account_invalid","ok":false}` {
		t.Fatalf("upload avatar response=%s", raw)
	}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","action":{"operation":"google_challenge","target":"bad"}}`)}, &Deps{Network: network})
	if string(raw) != `{"error":"account_invalid","ok":false}` {
		t.Fatalf("google challenge response=%s", raw)
	}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","action":{"operation":"google_cancel"}}`)}, &Deps{Network: network})
	if string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("google cancel response=%s", raw)
	}
	for _, action := range []string{
		`{"operation":"apple_login","challenge_id":"c","identity_token":""}`,
		`{"operation":"google_code_login","challenge_id":"c","code":""}`,
		`{"operation":"google_token_login","challenge_id":"c","id_token":"bad"}`,
		`{"operation":"apple_web_login","grant":"bad","code_verifier":"bad"}`,
	} {
		params := `{"directory":"` + directory + `","action":` + action + `}`
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(params)}, &Deps{Network: network})
		if string(raw) != `{"error":"account_invalid","ok":false}` {
			t.Fatalf("action=%s response=%s", action, raw)
		}
	}
	for _, action := range []string{
		`{"operation":"preferences_upload","preferences_directory":"relative"}`,
		`{"operation":"preferences_apply","preferences_directory":"relative","user_id":"u","preferences":{}}`,
	} {
		params := `{"directory":"` + directory + `","action":` + action + `}`
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(params)}, &Deps{Network: network})
		if string(raw) != `{"error":"account_invalid","ok":false}` {
			t.Fatalf("preferences action=%s response=%s", action, raw)
		}
	}
}

func TestAccountStatusSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me" {
			t.Errorf("unexpected status request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"user":{"id":"synthetic-user","display_name":"合成用户","created_at":"2026-01-01T00:00:00Z"},"identities":[]}`)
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"status"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"user":{"id":"synthetic-user","displayName":"合成用户","preferredName":"合成用户","createdAt":"2026-01-01T00:00:00Z"}}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountStatusSessionStoreAnonymousReturnsEmptyUser(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("anonymous status should not fetch profile: %s", r.URL.Path)
	})
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	store := account.NewHostSessionStorage(backend, account.AnonymousSlot, locks)
	if err := store.Save(account.SavedSession{
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("c", 64),
			RefreshToken: strings.Repeat("d", 64),
			TokenType:    "Bearer",
			ExpiresIn:    900,
			User:         account.User{ID: "anonymous-user"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"status"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"user":null}}` {
		t.Fatalf("response=%s", raw)
	}
}

type anonymousAccessRustFake struct{}

func (anonymousAccessRustFake) Call(context.Context, string, []byte) ([]byte, error) {
	return []byte(`{"ok":true,"value":{"access_token":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","user_id":"anonymous-user","anonymous":true}}`), nil
}

func TestAccountAvatarSessionStoreUsesGoWithoutAvatar(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me" {
			t.Errorf("unexpected avatar request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"user":{"id":"synthetic-user","display_name":"合成用户","created_at":"2026-01-01T00:00:00Z"},"identities":[]}`)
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"avatar"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":null}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountUploadAvatarSessionStoreUsesGo(t *testing.T) {
	imagePath := filepath.Join(t.TempDir(), "synthetic.png")
	if err := os.WriteFile(imagePath, []byte("\x89PNG\r\n\x1a\nsynthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "PUT /v1/users/me/avatar":
			w.WriteHeader(http.StatusNoContent)
		case "GET /v1/users/me":
			_, _ = io.WriteString(w, `{"user":{"id":"synthetic-user","display_name":"合成用户","created_at":"2026-01-01T00:00:00Z"},"identities":[]}`)
		default:
			t.Errorf("unexpected upload avatar request: %s %s", r.Method, r.URL.RequestURI())
		}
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
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"upload_avatar","path":"` + imagePath + `"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !json.Valid(raw) || strings.Contains(string(raw), `"error"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountStatusSessionStoreWithoutNetworkReportsUnavailable(t *testing.T) {
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"session_store":7,"action":{"operation":"status"}}`),
	}, &Deps{})
	if string(raw) != `{"error":"account_unavailable","ok":false}` {
		t.Fatalf("response=%s", raw)
	}
}

func TestAccountLinkPurposeWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"/synthetic","action":{"operation":"request_code","provider":"email","target":"user@example.com","purpose":"link"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountRejectsInvalidSourceBeforeFallback(t *testing.T) {
	for _, params := range []string{
		`{"action":{"operation":"status"}}`,
		`{"directory":"/synthetic","session_store":7,"action":{"operation":"status"}}`,
		`{"directory":"relative","action":{"operation":"status"}}`,
	} {
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(params)}, &Deps{})
		if string(raw) != `{"error":"account_invalid","ok":false}` {
			t.Fatalf("params=%s response=%s", params, raw)
		}
	}
}

func TestAccountGoogleCancelWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"google_cancel"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":null}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountGoogleLoginWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"google_login"}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountLegacyGoogleLoginWithoutNetworkUsesGoValidation(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
		User: account.User{ID: "synthetic-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"google_login"}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s rust=%v", raw, fallback.called)
	}
	if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}

	fallback = &accountRustRecorder{}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","legacy_directory":"` + t.TempDir() + `","action":{"operation":"google_login","extra":true}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s rust=%v", raw, fallback.called)
	}
}

func TestAccountLegacyCredentialLoginsWithoutNetworkUseGoValidation(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
		User: account.User{ID: "synthetic-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{
		`{"operation":"apple_login","challenge_id":"synthetic-challenge","identity_token":"synthetic-token"}`,
		`{"operation":"google_code_login","challenge_id":"synthetic-challenge","code":"synthetic-code"}`,
		`{"operation":"google_token_login","challenge_id":"synthetic-challenge","id_token":"synthetic-token"}`,
		`{"operation":"huawei_login","challenge_id":"synthetic-challenge","id_token":"synthetic-token"}`,
	} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
			t.Fatalf("action=%s response=%s rust=%v", action, raw, fallback.called)
		}
	}
	if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}

	for _, action := range []string{
		`{"operation":"apple_login","challenge_id":"","identity_token":""}`,
		`{"operation":"google_code_login","challenge_id":"","code":""}`,
		`{"operation":"google_token_login","challenge_id":"","id_token":""}`,
		`{"operation":"huawei_login","challenge_id":"","id_token":""}`,
	} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","legacy_directory":"` + t.TempDir() + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
			t.Fatalf("invalid action=%s response=%s rust=%v", action, raw, fallback.called)
		}
	}
}

func TestAccountAppleChallengeWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"apple_challenge"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountGoogleChallengeWithoutNetworkValidatesLoopbackAndDoesNotCallRust(t *testing.T) {
	for _, action := range []string{
		`{"operation":"google_challenge"}`,
		`{"operation":"google_challenge","target":"http://127.0.0.1:1024/callback"}`,
	} {
		t.Run(action, func(t *testing.T) {
			fallback := &accountRustRecorder{}
			raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
			if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
				t.Fatalf("response=%s, rust=%v", raw, fallback.called)
			}
		})
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"google_challenge","target":"bad"}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountGoogleCodeLoginWithoutNetworkValidatesAndDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"google_code_login","challenge_id":"synthetic-challenge","code":"synthetic-code"}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	fallback = &accountRustRecorder{}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"google_code_login","challenge_id":"","code":""}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountAppleLoginWithoutNetworkValidatesAndDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"apple_login","challenge_id":"synthetic-challenge","identity_token":"synthetic-token"}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	fallback = &accountRustRecorder{}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"apple_login","challenge_id":"","identity_token":""}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountGoogleTokenLoginWithoutNetworkValidatesAndDoesNotCallRust(t *testing.T) {
	for _, purpose := range []string{"", "link"} {
		fallback := &accountRustRecorder{}
		action := `{"operation":"google_token_login","challenge_id":"synthetic-challenge","id_token":"synthetic-token"}`
		if purpose != "" {
			action = `{"operation":"google_token_login","challenge_id":"synthetic-challenge","id_token":"synthetic-token","purpose":"` + purpose + `"}`
		}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
			t.Fatalf("purpose=%q response=%s, rust=%v", purpose, raw, fallback.called)
		}
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"google_token_login","challenge_id":"","id_token":""}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountAppleWebStartWithoutNetworkValidatesAndDoesNotCallRust(t *testing.T) {
	for _, purpose := range []string{"", "link"} {
		fallback := &accountRustRecorder{}
		action := `{"operation":"apple_web_start","app":"app.msime.android"}`
		if purpose != "" {
			action = `{"operation":"apple_web_start","app":"app.msime.android","purpose":"` + purpose + `"}`
		}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
			t.Fatalf("purpose=%q response=%s, rust=%v", purpose, raw, fallback.called)
		}
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"apple_web_start","app":"App.Msime"}}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountAppleWebLoginWithoutNetworkValidatesAndDoesNotCallRust(t *testing.T) {
	for _, purpose := range []string{"", "login", "link"} {
		fallback := &accountRustRecorder{}
		action := `{"operation":"apple_web_login","grant":"` + strings.Repeat("g", 42) + `A","code_verifier":"` + strings.Repeat("b", 43) + `"}`
		if purpose != "" {
			action = `{"operation":"apple_web_login","grant":"` + strings.Repeat("g", 42) + `A","code_verifier":"` + strings.Repeat("b", 43) + `","purpose":"` + purpose + `"}`
		}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
			t.Fatalf("purpose=%q response=%s, rust=%v", purpose, raw, fallback.called)
		}
	}
	for _, action := range []string{
		`{"operation":"apple_web_login","grant":"","code_verifier":"` + strings.Repeat("b", 43) + `"}`,
		`{"operation":"apple_web_login","grant":"` + strings.Repeat("g", 42) + `A","code_verifier":"short"}`,
	} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
			t.Fatalf("invalid action=%s response=%s, rust=%v", action, raw, fallback.called)
		}
	}
}

func TestAccountLegacyAppleWebWithoutNetworkUsesGoValidation(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
		User: account.User{ID: "synthetic-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	start := `{"operation":"apple_web_start","app":"app.msime.android"}`
	login := `{"operation":"apple_web_login","grant":"` + strings.Repeat("g", 42) + `A","code_verifier":"` + strings.Repeat("b", 43) + `"}`
	for _, action := range []string{start, login} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
			t.Fatalf("action=%s response=%s rust=%v", action, raw, fallback.called)
		}
	}
	if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}

	for _, action := range []string{
		`{"operation":"apple_web_start","app":"App.Msime"}`,
		`{"operation":"apple_web_login","grant":"bad","code_verifier":"short"}`,
	} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","legacy_directory":"` + t.TempDir() + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
			t.Fatalf("invalid action=%s response=%s rust=%v", action, raw, fallback.called)
		}
	}
}

func TestAccountRequestCodeWithoutNetworkValidatesAndDoesNotCallRust(t *testing.T) {
	for _, action := range []string{
		`{"operation":"request_code","provider":"email","target":"person@example.test"}`,
		`{"operation":"request_code","provider":"phone","target":"+8613800000000","purpose":"login"}`,
		`{"operation":"request_code","provider":"email","target":"person@example.test","purpose":"link"}`,
	} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
			t.Fatalf("action=%s response=%s, rust=%v", action, raw, fallback.called)
		}
	}
	for _, action := range []string{
		`{"operation":"request_code","provider":"unknown","target":"x"}`,
		`{"operation":"request_code","provider":"email","target":""}`,
		`{"operation":"request_code","provider":"phone","target":"+8613800000000","purpose":"link"}`,
	} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
			t.Fatalf("invalid action=%s response=%s, rust=%v", action, raw, fallback.called)
		}
	}
}

func TestAccountLegacyCodeLoginWithoutNetworkUsesGoValidation(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
		User: account.User{ID: "synthetic-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{
		`{"operation":"request_code","provider":"email","target":"person@example.test"}`,
		`{"operation":"login","challenge_id":"synthetic-challenge","code":"123456"}`,
	} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
			t.Fatalf("action=%s response=%s rust=%v", action, raw, fallback.called)
		}
	}
	if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}

	for _, action := range []string{
		`{"operation":"request_code","provider":"unknown","target":"x"}`,
		`{"operation":"login","challenge_id":"","code":""}`,
	} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","legacy_directory":"` + t.TempDir() + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
			t.Fatalf("invalid action=%s response=%s rust=%v", action, raw, fallback.called)
		}
	}
}

func TestAccountLegacyChallengesWithoutNetworkUseGoValidation(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
		User: account.User{ID: "synthetic-user"},
	}, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli())}); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{
		`{"operation":"apple_challenge"}`,
		`{"operation":"huawei_challenge"}`,
		`{"operation":"google_challenge"}`,
	} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
			t.Fatalf("action=%s response=%s rust=%v", action, raw, fallback.called)
		}
	}
	if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}

	for _, action := range []string{
		`{"operation":"apple_challenge","extra":true}`,
		`{"operation":"huawei_challenge","extra":true}`,
		`{"operation":"google_challenge","purpose":"link"}`,
	} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","legacy_directory":"` + t.TempDir() + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
			t.Fatalf("invalid action=%s response=%s rust=%v", action, raw, fallback.called)
		}
	}
}

func TestAccountRequestCodeSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/auth/challenges" {
			t.Errorf("unexpected challenge request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"challenge_id":"synthetic-challenge","expires_in":300}`)
	})
	rust := &hostSessionStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"request_code","provider":"email","target":"person@example.test"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"challengeId":"synthetic-challenge","expiresIn":300}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountLoginSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/auth/login" {
			t.Errorf("unexpected login request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"access_token":"`+strings.Repeat("a", 64)+`","refresh_token":"`+strings.Repeat("b", 64)+`","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-user","display_name":"Synthetic User","created_at":"2026-01-01T00:00:00Z"}}`)
	})
	rust := &hostSessionStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"login","challenge_id":"synthetic-challenge","code":"123456"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"id":"synthetic-user"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountGoogleCodeLoginSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/auth/login" {
			t.Errorf("unexpected Google login request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"access_token":"`+strings.Repeat("a", 64)+`","refresh_token":"`+strings.Repeat("b", 64)+`","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-google-user","display_name":"Synthetic Google","created_at":"2026-01-01T00:00:00Z"}}`)
	})
	rust := &hostSessionStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"google_code_login","challenge_id":"synthetic-challenge","code":"synthetic-code"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"id":"synthetic-google-user"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountGoogleTokenLoginSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/auth/login" {
			t.Errorf("unexpected Google token login request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"access_token":"`+strings.Repeat("a", 64)+`","refresh_token":"`+strings.Repeat("b", 64)+`","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-google-token-user","display_name":"Synthetic Google Token","created_at":"2026-01-01T00:00:00Z"}}`)
	})
	rust := &hostSessionStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"google_token_login","challenge_id":"synthetic-challenge","id_token":"a.b-c.d_e"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"id":"synthetic-google-token-user"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountHuaweiLoginSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/auth/login" {
			t.Errorf("unexpected Huawei login request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"access_token":"`+strings.Repeat("a", 64)+`","refresh_token":"`+strings.Repeat("b", 64)+`","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-huawei-user","display_name":"Synthetic Huawei","created_at":"2026-01-01T00:00:00Z"}}`)
	})
	rust := &hostSessionStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"huawei_login","challenge_id":"synthetic-challenge","id_token":"a.b-c.d_e"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"id":"synthetic-huawei-user"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountHuaweiChallengeSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/auth/challenges" {
			t.Errorf("unexpected Huawei challenge request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"challenge_id":"synthetic-huawei-challenge","expires_in":300,"nonce":"synthetic-huawei-nonce"}`)
	})
	rust := &hostSessionStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"huawei_challenge"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"challengeId":"synthetic-huawei-challenge","expiresIn":300,"nonce":"synthetic-huawei-nonce"}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountAppleLoginSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/auth/login" {
			t.Errorf("unexpected Apple login request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"access_token":"`+strings.Repeat("a", 64)+`","refresh_token":"`+strings.Repeat("b", 64)+`","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-apple-user","display_name":"Synthetic Apple","created_at":"2026-01-01T00:00:00Z"}}`)
	})
	rust := &hostSessionStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"apple_login","challenge_id":"synthetic-challenge","identity_token":"synthetic-identity-token"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"id":"synthetic-apple-user"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountAppleChallengeSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/auth/challenges" {
			t.Errorf("unexpected Apple challenge request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"challenge_id":"synthetic-apple-challenge","expires_in":300,"nonce":"synthetic-apple-nonce"}`)
	})
	rust := &hostSessionStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"apple_challenge"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"challengeId":"synthetic-apple-challenge","expiresIn":300,"nonce":"synthetic-apple-nonce"}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountGoogleChallengeSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/auth/challenges" {
			t.Errorf("unexpected Google challenge request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"challenge_id":"synthetic-google-challenge","expires_in":300,"nonce":"synthetic-google-nonce"}`)
	})
	rust := &hostSessionStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"google_challenge"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":{"challengeId":"synthetic-google-challenge","expiresIn":300,"nonce":"synthetic-google-nonce"}}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountGoogleCancelSessionStoreUsesGoWithoutRust(t *testing.T) {
	rust := &hostSessionStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"google_cancel"}}`)}, &Deps{Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":null}` || !rust.called("session_store") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountAppleWebStartSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/auth/apple/web" {
			t.Errorf("unexpected Apple web request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"authorization_url":"https://appleid.apple.com/auth/authorize?state=synthetic","expires_in":300}`)
	})
	rust := &hostSessionStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"apple_web_start","app":"com.synthetic.app"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"authorizationUrl":"https://appleid.apple.com/auth/authorize?state=synthetic"`) || !strings.Contains(string(raw), `"codeVerifier"`) || !rust.called("session_store") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountPreferencesApplySessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me/preferences/schema" {
			t.Errorf("unexpected preferences request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"fields":{"input.learning":{"type":"boolean"}},"maximum_bytes":1048576,"update_mode":"replace","revision_required":true}`)
	})
	preferencesStore := prefs.NewPreferencesStore(t.TempDir())
	if _, err := preferencesStore.WriteFirstDocument(); err != nil {
		t.Fatal(err)
	}
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	store := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	if err := store.Save(account.SavedSession{SessionID: &id, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()), Tokens: account.Tokens{AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "synthetic-user"}}}); err != nil {
		t.Fatal(err)
	}
	params := fmt.Sprintf(`{"session_store":7,"action":{"operation":"preferences_apply","preferences_directory":%q,"user_id":"synthetic-user","preferences":{"revision":7,"settings":{"input.learning":true}}}}`, preferencesStore.Directory())
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(params)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"ok":true`) || !rust.called("session_store") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountPreferencesUploadSessionStoreUsesGo(t *testing.T) {
	preferencesStore := prefs.NewPreferencesStore(t.TempDir())
	first, err := preferencesStore.WriteFirstDocument()
	if err != nil {
		t.Fatal(err)
	}
	local := first.Preferences
	local.Learning = true
	if _, err := preferencesStore.Save(first.Revision, local); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/users/me/preferences/schema":
			_, _ = io.WriteString(w, `{"fields":{"input.learning":{"type":"boolean"}},"maximum_bytes":1048576,"update_mode":"replace","revision_required":true}`)
		case "GET /v1/users/me/preferences":
			_, _ = io.WriteString(w, `{"revision":7,"settings":{"input.learning":false}}`)
		case "PUT /v1/users/me/preferences":
			_, _ = io.WriteString(w, `{"revision":8,"settings":{"input.learning":true}}`)
		default:
			t.Errorf("unexpected preferences request: %s %s", r.Method, r.URL.RequestURI())
		}
	})
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	store := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	if err := store.Save(account.SavedSession{SessionID: &id, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()), Tokens: account.Tokens{AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "synthetic-user"}}}); err != nil {
		t.Fatal(err)
	}
	params := fmt.Sprintf(`{"session_store":7,"action":{"operation":"preferences_upload","preferences_directory":%q}}`, preferencesStore.Directory())
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(params)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"revision":8`) || !rust.called("session_store") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountAppleWebLoginSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/auth/apple/web/login" {
			t.Errorf("unexpected Apple web login request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"access_token":"`+strings.Repeat("a", 64)+`","refresh_token":"`+strings.Repeat("b", 64)+`","token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-apple-web-user","display_name":"Synthetic Apple Web","created_at":"2026-01-01T00:00:00Z"}}`)
	})
	rust := &hostSessionStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"apple_web_login","grant":"` + strings.Repeat("g", 42) + `A","code_verifier":"` + strings.Repeat("b", 43) + `"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"id":"synthetic-apple-web-user"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountLoginWithoutNetworkValidatesAndDoesNotCallRust(t *testing.T) {
	for _, purpose := range []string{"", "login", "link"} {
		fallback := &accountRustRecorder{}
		action := `{"operation":"login","challenge_id":"synthetic-challenge","code":"123456"}`
		if purpose != "" {
			action = `{"operation":"login","challenge_id":"synthetic-challenge","code":"123456","purpose":"` + purpose + `"}`
		}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
			t.Fatalf("purpose=%q response=%s, rust=%v", purpose, raw, fallback.called)
		}
	}
	for _, action := range []string{
		`{"operation":"login","challenge_id":"","code":"123456"}`,
		`{"operation":"login","challenge_id":"synthetic-challenge","code":"short"}`,
	} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","action":` + action + `}`)}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
			t.Fatalf("invalid action=%s response=%s, rust=%v", action, raw, fallback.called)
		}
	}
}
