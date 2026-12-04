package svc

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"msime/core/account"
)

func TestAccountPreferencesApplyWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"preferences_apply","preferences_directory":"` + t.TempDir() + `","user_id":"synthetic-user","preferences":{"revision":1,"settings":{}}}}`),
	}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountPreferencesApplyWithoutNetworkStillRejectsInvalidDirectory(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"preferences_apply","preferences_directory":"relative","user_id":"synthetic-user","preferences":{}}}`),
	}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountPreferencesApplyLegacyDirectoryWithoutNetworkUsesGoValidation(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{Tokens: account.Tokens{
		AccessToken: "synthetic-access-token", RefreshToken: "synthetic-refresh-token", TokenType: "Bearer", ExpiresIn: 3600,
		User: account.User{ID: "synthetic-user"},
	}, ExpiresAtUnixMS: 1}); err != nil {
		t.Fatal(err)
	}
	params := `{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"preferences_apply","preferences_directory":"` + t.TempDir() + `","user_id":"synthetic-user","preferences":{"revision":1,"settings":{}}}}`
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(params)}, &Deps{Rust: fallback})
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
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"directory":"` + t.TempDir() + `","legacy_directory":"` + t.TempDir() + `","action":{"operation":"preferences_apply","preferences_directory":"relative","user_id":"synthetic-user","preferences":{}}}`)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s rust=%v", raw, fallback.called)
	}
}
