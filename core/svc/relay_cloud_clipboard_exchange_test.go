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

func TestRelayCloudClipboardExchangeUsesGoWebDAV(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if r.URL.Path != "/dav/v1/users/me/clipboard" || !ok {
			t.Fatalf("target or auth = %s, %v", r.URL.String(), r.Header)
		}
		if user != "synthetic" || password != "synthetic-password" {
			t.Fatalf("credentials = %q/%q", user, password)
		}
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, `{"items":[]}`)
	}))
	defer server.Close()
	network := netx.NewService(netx.Options{SystemProxy: func() (string, string, string) { return "", "", "" }})
	defer network.Close()
	params := []byte(`{"backend":"webdav","url":"` + server.URL + `/dav/","username":"synthetic","password":"synthetic-password","directory":"/synthetic","method":"GET","path":"/v1/users/me/clipboard"}`)
	raw := relayCloudClipboardExchange(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard_exchange", Params: params}, &Deps{Network: network})
	if string(raw) != `{"ok":true,"value":{"status":207,"body":"{\"items\":[]}"}}` {
		t.Fatalf("response = %s", raw)
	}
}

func TestRelayCloudClipboardExchangeWebDAVWithoutNetworkDoesNotUseRust(t *testing.T) {
	params := []byte(`{"backend":"webdav","url":"https://dav.example.test/dav","username":"synthetic","password":"synthetic-password","directory":"/synthetic","method":"GET","path":"/v1/users/me/clipboard"}`)
	raw := relayCloudClipboardExchange(&Request{Ctx: context.Background(), Method: "relay_cloud_clipboard_exchange", Params: params}, &Deps{})
	if string(raw) != `{"error":"relay_unavailable","ok":false}` {
		t.Fatalf("missing WebDAV network = %s", raw)
	}
}
