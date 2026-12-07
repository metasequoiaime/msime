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

func TestCommunityStoreCandidateReadUsesGoHTTP(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !strings.HasPrefix(r.URL.Path, "/v1/community/candidate-skins") {
			t.Fatalf("unexpected candidate request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"skins":[{"id":"11111111-1111-4111-8111-111111111111","package_id":"synthetic-package","name":"合成皮肤","description":"合成候选皮肤","author":"合成作者","version":"1.0.0","license":{"code":"MIT","assets":"MIT","source":"https://example.test"},"size":1,"file_count":1,"downloads":0,"rating_count":0,"rating_average":0,"owned":false,"my_rating":0,"created_at":"2026-01-01T00:00:00Z","visibility":"public","updated_at":"2026-01-01T00:00:00Z"}],"has_more":false}`)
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
	raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"candidate_skin_list","offset":0,"search":"","mine":false}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"合成皮肤"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("community") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestCommunityStoreCandidateWriteUsesGoHTTP(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || !strings.HasSuffix(r.URL.Path, "/rating") {
			t.Fatalf("unexpected candidate write: %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"stars":5}`)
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
	raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"candidate_skin_rate","id":"11111111-1111-4111-8111-111111111111","stars":5}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"stars":5`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("community") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}
