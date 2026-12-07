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

func TestCommunityStoreResourceReadUsesGoBoundary(t *testing.T) {
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	sessionID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	store := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	if err := store.Save(account.SavedSession{SessionID: &sessionID, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()), Tokens: account.Tokens{AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "synthetic-user"}}}); err != nil {
		t.Fatal(err)
	}
	raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"resource_list","kind":"dictionary","scope":"","search":"","offset":0}}`)}, &Deps{Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"error":"community_unavailable","ok":false}` || rust.called("community") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
	invalid := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"resource_list","kind":"unknown","scope":"","search":"","offset":0}}`)}, &Deps{Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(invalid), "community_unavailable") || rust.called("community") {
		t.Fatalf("invalid response=%s calls=%v", invalid, rust.calls)
	}
}

func TestCommunityStoreResourceWriteUsesGoHTTP(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/community/resources":
			_, _ = io.WriteString(w, `{"id":"11111111-1111-4111-8111-111111111111","revision":3}`)
		case "GET /v1/users/me/dictionaries/quick/catalog":
			_, _ = io.WriteString(w, `{"entries":[],"normalized":"","offset":0,"has_more":false,"revision":40}`)
		case "POST /v1/community/resources/11111111-1111-4111-8111-111111111111/apply":
			_, _ = io.WriteString(w, `{"resource_revision":2,"revision":43,"imported":3}`)
		case "PUT /v1/community/resources/11111111-1111-4111-8111-111111111111/save":
			_, _ = io.WriteString(w, `{"saved":true}`)
		case "PUT /v1/community/resources/11111111-1111-4111-8111-111111111111/rating":
			_, _ = io.WriteString(w, `{"stars":5}`)
		case "DELETE /v1/community/resources/11111111-1111-4111-8111-111111111111":
			_, _ = io.WriteString(w, `{"deleted":true}`)
		default:
			t.Fatalf("unexpected resource write: %s %s", r.Method, r.URL.Path)
		}
	})
	const id = "11111111-1111-4111-8111-111111111111"
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	sessionID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	store := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	if err := store.Save(account.SavedSession{SessionID: &sessionID, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()), Tokens: account.Tokens{AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "synthetic-user"}}}); err != nil {
		t.Fatal(err)
	}
	raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"resource_publish","id":"` + id + `","kind":"phrase","name":"Synthetic","description":"","content":{"phrases":[{"text":"synthetic"}]},"revision":0}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"revision":3`) {
		t.Fatalf("publish response=%s", raw)
	}
	raw = communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"resource_apply","id":"` + id + `","resource_revision":2}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"imported":3`) {
		t.Fatalf("apply response=%s", raw)
	}
	raw = communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"resource_save","id":"` + id + `","saved":true}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("save response=%s", raw)
	}
	raw = communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"resource_rate","id":"` + id + `","stars":5}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if !strings.Contains(string(raw), `"stars":5`) {
		t.Fatalf("rating response=%s", raw)
	}
	raw = communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":{"operation":"resource_unpublish","id":"` + id + `"}}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("unpublish response=%s", raw)
	}
	if !rust.called("session_store") || rust.called("account_access_token") || rust.called("community") {
		t.Fatalf("resource write fell back to Rust: %v", rust.calls)
	}
}
