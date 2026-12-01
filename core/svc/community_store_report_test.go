package svc

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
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
	rust := &communityStoreRustFake{}
	request := []byte(`{"session_store":7,"action":{"operation":"report","kind":"skins","id":"11111111-1111-4111-8111-111111111111","reason":"其他","detail":"合成报告"}}`)
	raw := communityCall(&Request{Ctx: context.Background(), Method: "community", Params: request}, &Deps{Network: network, Rust: rust})
	if string(raw) != `{"ok":true,"value":null}` || !rust.called("account_access_token") || rust.called("community") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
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
