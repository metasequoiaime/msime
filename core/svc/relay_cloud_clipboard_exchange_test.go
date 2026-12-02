package svc

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"msime/core/netx"
	"msime/core/router"
	"msime/core/wire"
)

func TestRelayCloudClipboardExchangeUsesGoHTTPRelay(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/prefix/v1/users/me/clipboard/items" || r.URL.RawQuery != "op=1" {
			t.Errorf("request target = %s %s, want prefixed clipboard path", r.Method, r.URL.String())
		}
		if r.Header.Get("Accept") != "application/json" || r.Header.Get("Authorization") != "Bearer synthetic-token-1234" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("request headers = %#v", r.Header)
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"sealed":true}` {
			t.Errorf("request body = %q", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"ready"}`)
	}))
	defer server.Close()

	core := wire.New(wire.Options{})
	defer core.Close()
	network := netx.NewService(netx.Options{SystemProxy: func() (string, string, string) { return "", "", "" }})
	defer network.Close()
	Register(core, &Deps{Network: network})
	raw, err := core.Call(context.Background(), "relay_cloud_clipboard_exchange", []byte(`{"url":"`+server.URL+`/prefix/","token":"synthetic-token-1234","method":"POST","path":"/v1/users/me/clipboard/items?op=1","body":"{\"sealed\":true}"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"status":200,"body":"{\"status\":\"ready\"}"}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("server calls = %d, want 1", calls.Load())
	}
}

func TestRelayCloudClipboardExchangeMapsHTTPResults(t *testing.T) {
	for _, test := range []struct {
		name      string
		status    int
		body      string
		want      string
		wantError string
	}{
		{name: "unauthorized", status: http.StatusUnauthorized, wantError: "relay_unauthorized"},
		{name: "bad request", status: http.StatusBadRequest, body: `{"error":"invalid"}`, want: `{"status":400,"body":"{\"error\":\"invalid\"}"}`},
		{name: "oversized success", status: http.StatusOK, body: strings.Repeat("x", relayCloudClipboardExchangeResponseLimit+1), wantError: "relay_unavailable"},
		{name: "invalid success utf8", status: http.StatusOK, body: string([]byte{0xff}), wantError: "relay_unavailable"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
				_, _ = io.WriteString(w, test.body)
			}))
			defer server.Close()
			network := netx.NewService(netx.Options{SystemProxy: func() (string, string, string) { return "", "", "" }})
			defer network.Close()
			raw := relayCloudClipboardExchange(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard_exchange", Params: []byte(`{"url":"` + server.URL + `","token":"synthetic-token-1234","method":"GET","path":"/v1/users/me/clipboard"}`)}, &Deps{Network: network})
			if test.wantError != "" {
				want := `{"error":"` + test.wantError + `","ok":false}`
				if string(raw) != want {
					t.Fatalf("response = %s, want %s", raw, want)
				}
				return
			}
			want := `{"ok":true,"value":` + test.want + `}`
			if string(raw) != want {
				t.Fatalf("response = %s, want %s", raw, want)
			}
		})
	}
}

func TestRelayCloudClipboardExchangeValidatesBeforeNetwork(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("invalid request reached server") }))
	defer server.Close()
	network := netx.NewService(netx.Options{SystemProxy: func() (string, string, string) { return "", "", "" }})
	defer network.Close()
	for _, test := range []struct {
		name string
		body string
		want string
	}{
		{name: "unknown field", body: `{"url":"` + server.URL + `","token":"synthetic-token-1234","method":"GET","path":"/v1/users/me/clipboard","extra":true}`, want: `{"error":"invalid_cloud_clipboard","ok":false}`},
		{name: "bad method", body: `{"url":"` + server.URL + `","token":"synthetic-token-1234","method":"PATCH","path":"/v1/users/me/clipboard"}`, want: `{"error":"invalid_cloud_clipboard","ok":false}`},
		{name: "bad path", body: `{"url":"` + server.URL + `","token":"synthetic-token-1234","method":"GET","path":"/v1/users/me/clipboard/../x"}`, want: `{"error":"invalid_cloud_clipboard","ok":false}`},
		{name: "bad relay config", body: `{"url":"https://relay.example.test","token":"short","method":"GET","path":"/v1/users/me/clipboard"}`, want: `{"error":"relay_not_configured","ok":false}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw := relayCloudClipboardExchange(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard_exchange", Params: []byte(test.body)}, &Deps{Network: network})
			if string(raw) != test.want {
				t.Fatalf("response = %s, want %s", raw, test.want)
			}
		})
	}
}

func TestRelayCloudClipboardExchangeKeepsWebDAVOnRust(t *testing.T) {
	fallback := &relayCloudClipboardExchangeRustFake{}
	params := []byte(`{"backend":"webdav","url":"https://dav.example.test/dav","username":"synthetic","password":"synthetic","directory":"/synthetic","method":"GET","path":"/v1/users/me/clipboard"}`)
	raw := relayCloudClipboardExchange(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard_exchange", Params: params}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"relay_unavailable","ok":false}` || fallback.params != nil {
		t.Fatalf("missing WebDAV network = %s, params = %s", raw, fallback.params)
	}
	fallback.params = nil
	raw = relayCloudClipboardExchange(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard_exchange", Params: params}, &Deps{Network: &netx.Service{}, Rust: fallback})
	if string(raw) != `{"ok":true,"value":{"owner":"rust"}}` || string(fallback.params) != string(params) {
		t.Fatalf("response = %s, params = %s", raw, fallback.params)
	}
	fallback.params = nil
	raw = relayCloudClipboardExchange(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard_exchange", Params: []byte(`{"url":"https://relay.example.test","token":"synthetic-token-1234","method":"GET","path":"/v1/users/me/clipboard"}`)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"relay_unavailable","ok":false}` {
		t.Fatalf("missing network = %s", raw)
	}
	if fallback.params != nil {
		t.Fatal("HTTP relay called Rust without a network service")
	}
	raw = relayCloudClipboardExchange(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard_exchange", Params: []byte(`{"backend":"webdav","url":"https://dav.example.test/dav","username":"","password":"synthetic","directory":"/synthetic","method":"GET","path":"/v1/users/me/clipboard"}`)}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"relay_not_configured","ok":false}` {
		t.Fatalf("invalid WebDAV credentials = %s", raw)
	}
}

type relayCloudClipboardExchangeRustFake struct{ params []byte }

func (f *relayCloudClipboardExchangeRustFake) Call(_ context.Context, method string, params []byte) ([]byte, error) {
	if method != "relay_cloud_clipboard_exchange" {
		return nil, wire.Fail("wrong method", nil)
	}
	f.params = append([]byte(nil), params...)
	return []byte(`{"ok":true,"value":{"owner":"rust"}}`), nil
}

var _ router.Caller = (*relayCloudClipboardExchangeRustFake)(nil)
