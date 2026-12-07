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

func TestCommunityStoreReportUsesGoHTTPWithRustTokenBridge(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/community/reports" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Fatalf("unexpected report request: %s %s %s", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"kind":"skins"`) || !strings.Contains(string(body), `"reason":"其他"`) {
			t.Fatalf("unexpected report body: %s", body)
		}
		_, _ = io.WriteString(w, `{"reported":true}`)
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
	request := []byte(`{"session_store":7,"action":{"operation":"report","kind":"skins","id":"11111111-1111-4111-8111-111111111111","reason":"其他","detail":"合成报告"}}`)
	raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: request}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	if string(raw) != `{"ok":true,"value":null}` || !rust.called("session_store") || rust.called("account_access_token") || rust.called("community") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestCommunityStoreModerationUsesGoHTTP(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/community/blocks":
			_, _ = io.WriteString(w, `{"block":{"id":"22222222-2222-4222-8222-222222222222","name":"合成作者","created_at":"2026-01-01T00:00:00Z"}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/community/blocks":
			_, _ = io.WriteString(w, `{"items":[]}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/community/blocks/22222222-2222-4222-8222-222222222222":
			_, _ = io.WriteString(w, `{"blocked":false}`)
		default:
			t.Fatalf("unexpected moderation request: %s %s", r.Method, r.URL.Path)
		}
	})
	for _, action := range []string{
		`{"operation":"block","kind":"skins","id":"11111111-1111-4111-8111-111111111111"}`,
		`{"operation":"block_list"}`,
		`{"operation":"unblock","id":"22222222-2222-4222-8222-222222222222"}`,
	} {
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
		raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: []byte(`{"session_store":7,"action":` + action + `}`)}, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
		if strings.Contains(string(raw), `"host_unavailable"`) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("community") {
			t.Fatalf("action=%s response=%s calls=%v", action, raw, rust.calls)
		}
	}
}

type communityStoreRustFake struct{ calls []string }

func (f *communityStoreRustFake) Call(_ context.Context, method string, _ []byte) ([]byte, error) {
	f.calls = append(f.calls, method)
	if method != "account_access_token" {
		return []byte(`{"ok":false,"error":"unexpected"}`), nil
	}
	return []byte(`{"ok":true,"value":{"access_token":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","user_id":"synthetic-user","anonymous":false}}`), nil
}

func (f *communityStoreRustFake) called(method string) bool {
	for _, value := range f.calls {
		if value == method {
			return true
		}
	}
	return false
}
