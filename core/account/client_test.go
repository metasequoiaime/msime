package account

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"msime/core/base/serde"
	"msime/core/netx"
	"msime/core/prefs"
)

func testClient(t *testing.T, handler http.HandlerFunc) (*BackendClient, *netx.Service) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	network := netx.NewService(netx.Options{})
	t.Cleanup(func() { _ = network.Close() })
	client, err := newClient(network, server.URL, true, DefaultUserAgent)
	if err != nil {
		t.Fatal(err)
	}
	return client, network
}

func TestAccountRequestOriginBoundary(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	for _, origin := range []string{"", "https:", "file:///tmp/account", "http://api.msime.app", "http://localhost:1234", "http://[::1]:1234", "https://user@api.msime.app", "https://:password@api.msime.app", "https://api.msime.app?", "https://api.msime.app#"} {
		if _, err := newClient(network, origin, true, DefaultUserAgent); err != Invalid {
			t.Errorf("origin %q: %v", origin, err)
		}
	}
	if _, err := NewClientWithUserAgent(network, DefaultUserAgent); err != Invalid {
		t.Errorf("explicit agent validator: %v", err)
	}
	client, err := NewClient(network)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, want string }{
		{"/v1/users/me", "https://api.msime.app/v1/users/me"},
		{"/v1/../outside", "https://api.msime.app/outside"},
		{"/v1/%2e%2e/outside", "https://api.msime.app/outside"},
		{"/v1/a^b?q=x%20y", "https://api.msime.app/v1/a^b?q=x%20y"},
		{"/v1/%", "https://api.msime.app/v1/%"},
		{"/v1/中文?q=空 格", "https://api.msime.app/v1/%E4%B8%AD%E6%96%87?q=%E7%A9%BA%20%E6%A0%BC"},
		{"/v1/a\nb\tc", "https://api.msime.app/v1/abc"},
	} {
		request, err := client.prepare(context.Background(), "GET", c.path, nil, nil, jsonPolicy())
		if err != nil || request.URL.String() != c.want {
			t.Errorf("%q: %v, %v; want %s", c.path, request, err, c.want)
		}
	}
	for _, path := range []string{"/v1", "/v2/test", "//evil.invalid/v1/test", "https://evil.invalid/v1/test", "/v1/test#", "/v1/test#fragment", "/v1/test?q=\\"} {
		if _, err := client.prepare(context.Background(), "GET", path, nil, nil, jsonPolicy()); err != Invalid {
			t.Errorf("accepted path %q: %v", path, err)
		}
	}
}

func TestAccountOpaqueTargetCannotChangeAuthority(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("invalid Opaque target reached the server")
	})
	for _, opaque := range []string{"//other.invalid/v1/x", "/v1/x", "//127.0.0.1/v1/x", "//"} {
		request, err := client.prepare(context.Background(), "GET", "/v1/x", nil, nil, jsonPolicy())
		if err != nil {
			t.Fatal(err)
		}
		request.URL.Path = ""
		request.URL.Opaque = opaque
		if response, err := client.http.Do(request); err == nil {
			_ = response.Body.Close()
			t.Fatalf("accepted opaque authority: %q", opaque)
		}
	}
}

func TestAccountRequestBytesAndBodyOwnership(t *testing.T) {
	type observed struct{ target, method, agent, accept, contentType, auth, body string }
	requests := make(chan observed, 4)
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests <- observed{r.RequestURI, r.Method, r.UserAgent(), r.Header.Get("Accept"), r.Header.Get("Content-Type"), r.Header.Get("Authorization"), string(body)}
		_, _ = io.WriteString(w, "{}")
	})
	token := strings.Repeat("a", 64)
	for _, body := range [][]byte{nil, {}, []byte(`{"value":"<>&中文"}`)} {
		copy := append([]byte(nil), body...)
		request, err := client.prepare(context.Background(), "GET", "/v1/a^b?q=x%20y", &token, body, jsonPolicy())
		if err != nil {
			t.Fatal(err)
		}
		if len(body) > 0 {
			body[0] = 'x'
		}
		response, err := client.send(request, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := readDetailedResponse(response, 1024); err != nil {
			t.Fatal(err)
		}
		got := <-requests
		contentType := ""
		if body != nil {
			contentType = "application/json"
		}
		want := observed{"/v1/a^b?q=x%20y", "GET", DefaultUserAgent, "application/json", contentType, "Bearer " + token, string(copy)}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	}
}

func TestAccountResponseLimitsAndFailureStages(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/redirect":
			w.Header().Set("Location", "/v1/success")
			w.WriteHeader(302)
		case "/v1/forbidden":
			w.Header().Set("Retry-After", "+12")
			w.WriteHeader(403)
			_, _ = io.WriteString(w, `{"error":{"code":"blocked_content"}}`)
		case "/v1/error-too-large":
			w.WriteHeader(403)
			_, _ = io.WriteString(w, `{"error":{"code":"blocked_content"},"padding":"`+strings.Repeat("x", 4096)+`"}`)
		case "/v1/large":
			_, _ = io.WriteString(w, strings.Repeat("x", 65))
		case "/v1/truncated":
			w.Header().Set("Content-Length", "10")
			_, _ = io.WriteString(w, "short")
		default:
			_, _ = io.WriteString(w, `{"value":"ok"}`)
		}
	})
	policy := jsonPolicy()
	policy.responseLimit = 64
	for _, c := range []struct {
		path   string
		err    Error
		status bool
	}{{"redirect", Unavailable, true}, {"forbidden", BlockedContent, true}, {"error-too-large", Forbidden, true}, {"large", Unavailable, false}, {"truncated", Unavailable, false}} {
		_, err := client.requestDetailed(context.Background(), "GET", "/v1/"+c.path, nil, nil, policy)
		var failure Failure
		if !errors.As(err, &failure) || failure.Err != c.err || (failure.Status != nil) != c.status || failure.NetworkFailure {
			t.Errorf("%s: %+v", c.path, err)
		}
		if c.path == "forbidden" && (failure.RetryAfterSeconds == nil || *failure.RetryAfterSeconds != 12) {
			t.Errorf("retry: %+v", failure)
		}
	}
	policy.requestLimit = 2
	if _, err := client.requestDetailed(context.Background(), "POST", "/invalid", nil, []byte("big"), policy); err.(Failure).Code() != "account_too_large" {
		t.Fatalf("detailed preflight: %v", err)
	}
	if _, err := client.request(context.Background(), "POST", "/invalid", nil, []byte("big"), policy); err != Invalid {
		t.Fatalf("old preflight: %v", err)
	}
	badToken := "bad\x00header"
	if _, err := client.requestDetailed(context.Background(), "GET", "/v1/success", &badToken, nil, policy); err.(Failure).Err != Invalid {
		t.Fatalf("detailed builder failure: %v", err)
	}
	if _, err := client.request(context.Background(), "GET", "/v1/success", &badToken, nil, policy); err != Unavailable {
		t.Fatalf("old builder failure: %v", err)
	}
}

func TestAccountJSONUsesSerdeResponseContract(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.URL.Query().Get("body"))
	})
	type response struct {
		_     serde.Serde `serde:"Response"`
		Value string      `serde:"value"`
	}
	for _, c := range []struct {
		body  string
		valid bool
	}{{`{"value":"ok"}`, true}, {`["ok"]`, true}, {`{"extra":1,"extra":2,"value":"ok"}`, true}, {`{}`, false}, {`{"value":null}`, false}, {`{"value":"a","value":"b"}`, false}} {
		path := "/v1/result?body=" + url.QueryEscape(c.body)
		_, err := requestJSON[response](context.Background(), client, "GET", path, nil, nil, jsonPolicy(), false)
		if (err == nil) != c.valid || err != nil && err != Unavailable {
			t.Errorf("%s: %v", c.body, err)
		}
	}
}

func TestAccountRequestCancellationAndPoolPolicy(t *testing.T) {
	started := make(chan struct{}, 1)
	client, network := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := client.requestDetailed(ctx, "GET", "/v1/wait", nil, nil, jsonPolicy())
		done <- err
	}()
	<-started
	cancel()
	if err := <-done; !err.(Failure).NetworkFailure {
		t.Errorf("cancelled send: %v", err)
	}
	// 固定回环源站不使用代理，即使 required 配置坏了也不能把本机凭据交给代理。
	network.Install(prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeCustomRequired, ProxyServer: "bad"})
	if _, err := newClient(network, "http://127.0.0.1:1234", true, DefaultUserAgent); err != nil {
		t.Errorf("loopback policy: %v", err)
	}
	if _, err := NewClient(network); err != Unavailable {
		t.Errorf("required policy: %v", err)
	}
}
