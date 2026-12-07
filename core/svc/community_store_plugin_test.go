package svc

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"uuid"
)

func TestCommunityStorePluginListUsesGoHTTP(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/community/plugins" {
			t.Fatalf("unexpected plugin request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"plugins":[{"id":"11111111-1111-4111-8111-111111111111","kind":"effect","plugin_id":"synthetic","name":"合成插件","description":"","author":"合成作者","version":"1","license":"MIT","size":1,"sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","downloads":0,"rating_count":0,"rating_average":0,"owned":false,"my_rating":0,"created_at":"2026-01-01T00:00:00Z"}],"has_more":false}`)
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
	raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"plugin_list","offset":0,"search":"","mine":false}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"合成插件"`) || !rust.called("session_store") || rust.called("community") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}
