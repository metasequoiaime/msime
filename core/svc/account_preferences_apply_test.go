package svc

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/prefs"
)

func TestAccountLegacyPreferencesApplyUsesAdoptedSession(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	legacyStore := account.NewFileSessionStorage(legacy, account.NativeLayout)
	if err := legacyStore.Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	store := prefs.NewPreferencesStore(t.TempDir())
	before, err := store.WriteFirstDocument()
	if err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me/preferences/schema" ||
			r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected preferences schema request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, `{"fields":{"input.learning":{"type":"boolean"}},"maximum_bytes":1048576,"update_mode":"replace","revision_required":true}`)
	})
	fallback := &accountRustRecorder{}
	request := &Request{Ctx: context.Background(), Method: "account"}
	deps := &Deps{Network: network, Rust: fallback}
	base := `{"directory":%q,"legacy_directory":%q,"action":{"operation":"preferences_apply","preferences_directory":%q,"user_id":"synthetic-user","preferences":%s}}`
	request.Params = fmt.Appendf(nil, base, directory, legacy, store.Directory(), `{"settings":{}}`)
	if raw := accountRequestCall(request, deps); fallback.called || string(raw) != `{"error":"account_invalid","ok":false}` {
		t.Fatalf("invalid response=%s, rust=%v", raw, fallback.called)
	}
	if saved, err := legacyStore.Load(); err != nil || saved == nil {
		t.Fatalf("invalid request moved the old session: %v", err)
	}

	request.Params = fmt.Appendf(nil, base, directory, legacy, store.Directory(),
		fmt.Sprintf(`{"revision":7,"settings":{"input.learning":%t}}`, !before.Preferences.Learning))
	if raw := accountRequestCall(request, deps); fallback.called || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("apply response=%s, rust=%v", raw, fallback.called)
	}
	after, err := store.Load()
	if err != nil || after.Revision != before.Revision+1 || after.Preferences.Learning == before.Preferences.Learning {
		t.Fatalf("settings apply did not save the new revision: revision=%d, err=%v", after.Revision, err)
	}
	if saved, err := legacyStore.Load(); err != nil || saved != nil {
		t.Fatalf("old session remains after applying settings: %v", err)
	}
}
