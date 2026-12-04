package svc

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"msime/core/account"
	"msime/core/base/sjson"
)

func TestAccountPreferencesPutWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"preferences_put","revision":7,"document":{"input.enabled":true}}}`),
	}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountPreferencesPutWithoutNetworkStillRejectsInvalidAction(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"preferences_put","revision":7,"document":{},"extra":true}}`),
	}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountPreferencesPutLegacyDirectoryWithoutNetworkUsesGoValidation(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	seedPluginInstallAccount(t, legacy)
	params, err := sjson.Marshal(map[string]any{
		"directory": directory, "legacy_directory": legacy,
		"action": map[string]any{"operation": "preferences_put", "revision": 7, "document": map[string]bool{"input.enabled": true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("valid response=%s rust=%v", raw, fallback.called)
	}
	if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}

	params, err = sjson.Marshal(map[string]any{
		"directory": t.TempDir(), "legacy_directory": t.TempDir(),
		"action": map[string]any{"operation": "preferences_put", "revision": 7, "document": map[string]bool{}, "extra": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback = &accountRustRecorder{}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s rust=%v", raw, fallback.called)
	}
}
