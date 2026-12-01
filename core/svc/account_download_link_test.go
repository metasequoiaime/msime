package svc

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"msime/core/netx"
)

func TestAccountDownloadLinkSessionStoreUsesGo(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/users/me/download-link" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"sent_to":"synthetic@example.test"}`)
	})
	rust := &communityStoreRustFake{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: []byte(`{"session_store":7,"action":{"operation":"download_link","platform":"windows"}}`)}, &Deps{Network: network, Rust: rust})
	if string(raw) != `{"ok":true,"value":{"sent_to":"synthetic@example.test"}}` || rust.called("account") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestAccountDownloadLinkRejectsInvalidPlatformBeforeRust(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"download_link","platform":"unknown"}}`),
	}, &Deps{Network: network, Rust: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountDownloadLinkRequiresSignedInAccount(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"download_link","platform":"windows"}}`),
	}, &Deps{Network: network, Rust: fallback})
	if string(raw) != `{"error":"account_unauthorized","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountDownloadLinkWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"download_link","platform":"windows"}}`),
	}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountDownloadLinkWithoutNetworkStillRejectsInvalidPlatform(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"download_link","platform":"unknown"}}`),
	}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountLegacyDownloadLinkUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	network := netx.NewService(netx.Options{})
	defer network.Close()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"download_link","platform":"windows"}}`),
	}, &Deps{Network: network, Rust: fallback})
	if string(raw) != `{"error":"account_unauthorized","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}
