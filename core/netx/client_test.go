package netx

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/prefs"
)

func testService(t *testing.T, options Options) *Service {
	t.Helper()
	if options.LookupEnv == nil {
		options.LookupEnv = func(string) (string, bool) { return "", false }
	}
	if options.SystemProxy == nil {
		options.SystemProxy = func() (string, string, string) { return "", "", "" }
	}
	service := NewService(options)
	t.Cleanup(func() { _ = service.Close() })
	return service
}

func testClient(t *testing.T, service *Service, profile Profile) *Client {
	t.Helper()
	client, err := service.Client(profile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func testRequest(t *testing.T, target string) *http.Request {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func testGet(t *testing.T, client *Client, target string) string {
	t.Helper()
	response, err := client.Do(testRequest(t, target))
	if err != nil {
		t.Fatal(err)
	}
	body, err := ReadBounded(response, 4096)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func testTLSOrigin(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *x509.CertPool) {
	return testTLSOriginWithCA(t, handler, false)
}

func testTLSOriginWithCA(t *testing.T, handler http.HandlerFunc, caAsLeaf bool) (*httptest.Server, *x509.CertPool) {
	t.Helper()
	rootKey := rootTestKey(t)
	rootTemplate := rootTestTemplate("synthetic HTTP root", time.Now())
	root := rootTestSign(t, rootTemplate, rootTemplate, &rootKey.PublicKey, rootKey)
	key := rootTestKey(t)
	template := rootTestTemplate("synthetic HTTP origin", time.Now())
	template.IsCA = caAsLeaf
	template.KeyUsage = x509.KeyUsageDigitalSignature
	if caAsLeaf {
		template.KeyUsage |= x509.KeyUsageCertSign
	}
	template.DNSNames = []string{"origin.synthetic", "child.origin.synthetic", "other.synthetic"}
	template.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	certificate := rootTestSign(t, template, root, &key.PublicKey, rootKey)
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{certificate.Raw, root.Raw}, PrivateKey: key}}}
	server.StartTLS()
	t.Cleanup(server.Close)
	pool := x509.NewCertPool()
	pool.AddCert(root)
	return server, pool
}

func testDialTo(address string) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, address)
	}
}

func TestHTTPHeadersCompressionTLSAndInputOwnership(t *testing.T) {
	var calls atomic.Int32
	origin, roots := testTLSOrigin(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.ProtoMajor != 1 || r.TLS.NegotiatedProtocol == "h2" || r.Header.Get("Accept-Encoding") != "" || r.Header.Get("Accept") != "*/*" || r.UserAgent() != "Synthetic/1" {
			t.Errorf("unexpected request headers or protocol: %s, %v", r.Proto, r.Header)
		}
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = io.WriteString(w, "unchanged compressed bytes")
	})
	service := testService(t, Options{RootCAs: roots, DialContext: testDialTo(origin.Listener.Addr().String())})
	client := testClient(t, service, Profile{UserAgent: "Synthetic/1", HTTPSOnly: true})
	request := testRequest(t, "https://origin.synthetic/body")
	if got := testGetRequest(t, client, request); got != "unchanged compressed bytes" || len(request.Header) != 0 {
		t.Fatal("decoded the body or changed the caller's headers", got, request.Header)
	}
	if _, err := client.Do(testRequest(t, "http://origin.synthetic/")); err == nil {
		t.Fatal("HTTPS-only client sent cleartext")
	}
	wrongHost := testClient(t, service, Profile{})
	if _, err := wrongHost.Do(testRequest(t, "https://wrong.synthetic/")); err == nil {
		t.Fatal("accepted a certificate for the wrong hostname")
	}
	untrusted := testClient(t, testService(t, Options{DialContext: testDialTo(origin.Listener.Addr().String())}), Profile{})
	if _, err := untrusted.Do(testRequest(t, "https://origin.synthetic/")); err == nil {
		t.Fatal("accepted an untrusted certificate")
	}
	if calls.Load() != 1 {
		t.Fatal("invalid request reached the origin", calls.Load())
	}
}

func testGetRequest(t *testing.T, client *Client, request *http.Request) string {
	t.Helper()
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	body, err := ReadBounded(response, 4096)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestRedirectCountCredentialStopAndHTTPSPerHop(t *testing.T) {
	var reached atomic.Int32
	origin, roots := testTLSOrigin(t, func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
		if r.URL.Path == "/downgrade" {
			w.Header().Set("Location", "http://origin.synthetic/trap")
			w.WriteHeader(http.StatusFound)
			return
		}
		n, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/"))
		if n > 0 {
			w.Header().Set("Location", fmt.Sprintf("/%d", n-1))
			w.WriteHeader(http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, "done")
	})
	service := testService(t, Options{RootCAs: roots, DialContext: testDialTo(origin.Listener.Addr().String())})
	credentials := testClient(t, service, Profile{})
	request := testRequest(t, "https://origin.synthetic/1")
	request.Header.Set("Authorization", "Bearer synthetic")
	response, err := credentials.Do(request)
	if err != nil || response.StatusCode != 302 || reached.Load() != 1 {
		t.Fatal("credential client followed a redirect", response, err)
	}
	_ = response.Body.Close()
	limited := testClient(t, service, Profile{RedirectLimit: 2, HTTPSOnly: true})
	if got := testGet(t, limited, "https://origin.synthetic/2"); got != "done" {
		t.Fatal(got)
	}
	before := reached.Load()
	if _, err := limited.Do(testRequest(t, "https://origin.synthetic/3")); err == nil || reached.Load()-before != 3 {
		t.Fatal("redirect limit did not allow exactly two hops", reached.Load()-before, err)
	}
	before = reached.Load()
	if _, err := limited.Do(testRequest(t, "https://origin.synthetic/downgrade")); err == nil || reached.Load()-before != 1 {
		t.Fatal("followed an HTTPS downgrade", err)
	}
}

func TestPolicyRefreshPreservesInflightRequestAndAtoBtoAEnvironment(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			close(started)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		_, _ = io.WriteString(w, "direct")
	}))
	defer origin.Close()
	proxyA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "proxy A") }))
	defer proxyA.Close()
	proxyB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "proxy B") }))
	defer proxyB.Close()
	var environment atomic.Value
	environment.Store(proxyA.URL)
	var samples atomic.Int32
	service := testService(t, Options{SystemProxy: func() (string, string, string) {
		samples.Add(1)
		return environment.Load().(string), "", ""
	}})
	service.Install(prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeNone})
	client := testClient(t, service, Profile{})
	request := testRequest(t, origin.URL+"/old")
	result := make(chan error, 1)
	go func() {
		response, err := client.Do(request)
		if err == nil {
			var body []byte
			body, err = ReadBounded(response, 1024)
			if err == nil && string(body) != "direct" {
				err = errors.New("old request changed policy")
			}
		}
		result <- err
	}()
	select {
	case <-started:
	case <-request.Context().Done():
		t.Fatal("old request never started")
	}
	service.Install(prefs.NetworkPreferences{})
	if samples.Load() != 0 {
		t.Fatal("Install read system configuration")
	}
	if got := testGet(t, client, origin.URL); got != "proxy A" || samples.Load() != 1 {
		t.Fatal(got, samples.Load())
	}
	once.Do(func() { close(release) })
	if err := <-result; err != nil {
		t.Fatal("policy switch canceled an in-flight request", err)
	}
	environment.Store(proxyB.URL)
	service.Install(prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeNone})
	service.Install(prefs.NetworkPreferences{})
	if got := testGet(t, client, origin.URL); got != "proxy A" || samples.Load() != 1 {
		t.Fatal("A-B-A without a request at B resampled environment", got, samples.Load())
	}
	service.Install(prefs.NetworkPreferences{ProxyServer: " "})
	if got := testGet(t, client, origin.URL); got != "proxy B" || samples.Load() != 2 {
		t.Fatal("distinct raw policy did not refresh", got, samples.Load())
	}
}

func TestRequiredProxyErrorOrderAndCustomLocalBypass(t *testing.T) {
	var proxyCalls atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { proxyCalls.Add(1); w.WriteHeader(502) }))
	defer proxy.Close()
	origin, roots := testTLSOrigin(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "direct") })
	service := testService(t, Options{RootCAs: roots})
	service.Install(prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeCustomRequired})
	if _, err := service.Client(Profile{}); !errors.Is(err, ErrRequiredProxy) {
		t.Fatal("generic required error missing", err)
	}
	if _, err := service.Client(Profile{Endpoint: "https://origin.synthetic"}); !errors.Is(err, ErrRequiredProxy) {
		t.Fatal("remote required error missing", err)
	}
	client := testClient(t, service, Profile{Endpoint: origin.URL})
	if got := testGet(t, client, origin.URL); got != "direct" {
		t.Fatal(got)
	}
	service.Install(prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeCustomRequired, ProxyServer: proxy.URL})
	custom := testClient(t, service, Profile{})
	if got := testGet(t, custom, origin.URL); got != "direct" || proxyCalls.Load() != 0 {
		t.Fatal("custom proxy received a local request", got)
	}
	for _, target := range []string{"https://[::1]/", "https://[fc00::1]/", "http://origin.synthetic/"} {
		request := testRequest(t, target)
		selected, err := custom.current.transport.Proxy(request)
		if err != nil || selected != nil {
			t.Fatal("local or cleartext request would use custom proxy", target, err)
		}
	}
}

func TestReadIdleTotalTimeoutBoundedBodyAndServiceClose(t *testing.T) {
	stream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		if r.URL.Path == "/continuous" {
			for range 6 {
				_, _ = io.WriteString(w, "x")
				w.(http.Flusher).Flush()
				select {
				case <-time.After(25 * time.Millisecond):
				case <-r.Context().Done():
					return
				}
			}
			return
		}
		<-r.Context().Done()
	}))
	defer stream.Close()
	service := testService(t, Options{})
	other := testService(t, Options{})
	idle := testClient(t, service, Profile{ReadIdleTimeout: 100 * time.Millisecond})
	if got := testGet(t, idle, stream.URL+"/continuous"); got != "xxxxxx" {
		t.Fatal("read idle became a total timeout", got)
	}
	response, err := idle.Do(testRequest(t, stream.URL+"/stall"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReadBounded(response, 20); !errors.Is(err, ErrReadIdle) {
		t.Fatal("stalled body did not time out", err)
	}
	total := testClient(t, service, Profile{TotalTimeout: 50 * time.Millisecond})
	response, err = total.Do(testRequest(t, stream.URL+"/continuous"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReadBounded(response, 20); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("total timeout missing", err)
	}
	response, err = total.DoWithTimeout(testRequest(t, stream.URL+"/continuous"), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if body, err := ReadBounded(response, 6); err != nil || string(body) != "xxxxxx" {
		t.Fatal("request override ignored", string(body), err)
	}
	response, err = idle.Do(testRequest(t, stream.URL+"/continuous"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReadBounded(response, 5); !errors.Is(err, ErrBodyLimit) {
		t.Fatal("body limit missing", err)
	}
	unlimited := testClient(t, service, Profile{})
	response, err = unlimited.Do(testRequest(t, stream.URL+"/stall"))
	if err != nil {
		t.Fatal(err)
	}
	_ = service.Close()
	if _, err := ReadBounded(response, 20); !errors.Is(err, ErrClosed) {
		t.Fatal("close did not cancel a body", err)
	}
	if _, err := service.Client(Profile{}); !errors.Is(err, ErrClosed) {
		t.Fatal("closed service reopened", err)
	}
	if _, err := unlimited.Do(testRequest(t, stream.URL)); !errors.Is(err, ErrClosed) {
		t.Fatal("closed client sent request", err)
	}
	if got := testGet(t, testClient(t, other, Profile{}), stream.URL+"/continuous"); got != "xxxxxx" {
		t.Fatal("another core was closed", got)
	}
}

func TestCONNECTAuthenticationStaysAtProxyAndPoolIsReused(t *testing.T) {
	var requests, connects atomic.Int32
	origin, roots := testTLSOrigin(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Proxy-Authorization") != "" || r.Header.Get("Authorization") != "Bearer synthetic-origin" {
			t.Error("proxy credentials reached the origin or origin credentials changed")
		}
		_, _ = io.WriteString(w, "tunneled")
	})
	var active sync.Map
	var workers sync.WaitGroup
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connects.Add(1)
		if r.Method != http.MethodConnect || r.Host != "origin.synthetic:443" || r.Header.Get("Proxy-Authorization") != "Basic c3ludGhldGljOnByb3h5" || r.Header.Get("Authorization") != "" || r.UserAgent() != "Synthetic/CONNECT" {
			t.Error("invalid CONNECT headers", r.Method, r.Host, r.Header)
			w.WriteHeader(407)
			return
		}
		upstream, err := net.DialTimeout("tcp", origin.Listener.Addr().String(), time.Second)
		if err != nil {
			t.Error(err)
			w.WriteHeader(502)
			return
		}
		connection, buffered, err := w.(http.Hijacker).Hijack()
		if err != nil {
			_ = upstream.Close()
			t.Error(err)
			return
		}
		workers.Add(1)
		defer workers.Done()
		active.Store(connection, upstream)
		defer active.Delete(connection)
		defer connection.Close()
		defer upstream.Close()
		_ = connection.SetDeadline(time.Now().Add(5 * time.Second))
		_ = upstream.SetDeadline(time.Now().Add(5 * time.Second))
		_, _ = buffered.WriteString("HTTP/1.1 200 Connection established\r\n\r\n")
		_ = buffered.Flush()
		copied := make(chan struct{})
		go func() { _, _ = io.Copy(upstream, buffered); _ = upstream.Close(); close(copied) }()
		_, _ = io.Copy(connection, upstream)
		_ = connection.Close()
		<-copied
	}))
	t.Cleanup(func() {
		proxy.Close()
		active.Range(func(key, value any) bool { _ = key.(net.Conn).Close(); _ = value.(net.Conn).Close(); return true })
		workers.Wait()
	})
	proxyAddress := strings.TrimPrefix(proxy.URL, "http://")
	service := testService(t, Options{RootCAs: roots, SystemProxy: func() (string, string, string) { return "", "http://synthetic:proxy@" + proxyAddress, "" }})
	client := testClient(t, service, Profile{UserAgent: "Synthetic/CONNECT", ConnectTimeout: time.Second})
	for range 2 {
		request := testRequest(t, "https://origin.synthetic/resource")
		request.Header.Set("Authorization", "Bearer synthetic-origin")
		if got := testGetRequest(t, client, request); got != "tunneled" {
			t.Fatal(got)
		}
	}
	if requests.Load() != 2 || connects.Load() != 1 {
		t.Fatal("connection pool was not reused", requests.Load(), connects.Load())
	}
}

func TestConnectTimeoutIncludesTLSAndIsClearedBeforeResponse(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		connection, err := listener.Accept()
		if err == nil {
			accepted <- connection
		}
	}()
	service := testService(t, Options{DialContext: testDialTo(listener.Addr().String())})
	client := testClient(t, service, Profile{ConnectTimeout: 75 * time.Millisecond})
	before := time.Now()
	if _, err := client.Do(testRequest(t, "https://origin.synthetic/")); err == nil {
		t.Fatal("TLS handshake outlived connection timeout")
	}
	if time.Since(before) > time.Second {
		t.Fatal("TLS timeout fell back to total request timeout")
	}
	select {
	case connection := <-accepted:
		_ = connection.Close()
	case <-time.After(time.Second):
		t.Fatal("connection was not accepted")
	}
	origin, roots := testTLSOrigin(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(150 * time.Millisecond):
			_, _ = io.WriteString(w, "slow response")
		case <-r.Context().Done():
		}
	})
	working := testClient(t, testService(t, Options{RootCAs: roots, DialContext: testDialTo(origin.Listener.Addr().String())}), Profile{ConnectTimeout: 75 * time.Millisecond})
	if got := testGet(t, working, "https://origin.synthetic/"); got != "slow response" {
		t.Fatal("connection deadline persisted into response", got)
	}
}

func TestCancellationAndCloseRaceDoNotRetainClientsOrRetiredPools(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer origin.Close()
	service := testService(t, Options{})
	service.Install(prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeNone})
	client := testClient(t, service, Profile{})
	ctx, cancel := context.WithCancel(context.Background())
	request, _ := http.NewRequestWithContext(ctx, "GET", origin.URL, nil)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err := ReadBounded(response, 10); !errors.Is(err, context.Canceled) {
		t.Fatal("caller cancellation lost", err)
	}
	var workers sync.WaitGroup
	for range 10 {
		workers.Go(func() { _ = client.Close(); _ = service.Close() })
	}
	workers.Wait()
	service.mu.RLock()
	count := len(service.clients)
	service.mu.RUnlock()
	client.mu.Lock()
	pools := len(client.pools)
	client.mu.Unlock()
	if count != 0 || pools != 0 {
		t.Fatal("closed owner retained resources", count, pools)
	}
}

func TestRedirectSensitiveHeadersAreRemovedOnSubdomainPortAndReturn(t *testing.T) {
	for _, route := range []string{"subdomain", "port", "return"} {
		t.Run(route, func(t *testing.T) {
			var calls atomic.Int32
			origin, roots := testTLSOrigin(t, func(w http.ResponseWriter, r *http.Request) {
				call := calls.Add(1)
				if call == 1 {
					if r.Header.Get("Authorization") != "Bearer synthetic" {
						t.Error("initial authorization lost")
					}
					location := "https://child.origin.synthetic/next"
					if route == "port" {
						location = "https://origin.synthetic:8443/next"
					}
					if route == "return" {
						location = "https://other.synthetic/next"
					}
					w.Header().Set("Location", location)
					w.WriteHeader(302)
					return
				}
				for _, name := range []string{"Authorization", "Cookie", "Cookie2", "Proxy-Authorization", "Www-Authenticate"} {
					if r.Header.Get(name) != "" {
						t.Errorf("sensitive %s survived redirect", name)
					}
				}
				if route == "return" && call == 2 {
					w.Header().Set("Location", "https://origin.synthetic/final")
					w.WriteHeader(302)
					return
				}
				_, _ = io.WriteString(w, "safe")
			})
			service := testService(t, Options{RootCAs: roots, DialContext: testDialTo(origin.Listener.Addr().String())})
			client := testClient(t, service, Profile{RedirectLimit: 3})
			request := testRequest(t, "https://origin.synthetic/start")
			for _, name := range []string{"Authorization", "Cookie", "Cookie2", "Proxy-Authorization", "Www-Authenticate"} {
				request.Header.Set(name, "Bearer synthetic")
			}
			if got := testGetRequest(t, client, request); got != "safe" {
				t.Fatal(got)
			}
		})
	}
}

func TestInstallDoesNotWaitForSystemProxyIOAndFailedRefreshKeepsOldPool(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	service := testService(t, Options{SystemProxy: func() (string, string, string) {
		close(entered)
		<-release
		return "", "", ""
	}})
	created := make(chan *Client, 1)
	go func() { client, _ := service.Client(Profile{}); created <- client }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("system reader did not start")
	}
	installed := make(chan struct{})
	go func() {
		service.Install(prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeCustomRequired})
		close(installed)
	}()
	select {
	case <-installed:
	case <-time.After(time.Second):
		t.Fatal("Install waited for system I/O")
	}
	once.Do(func() { close(release) })
	client := <-created
	if client == nil {
		t.Fatal("client construction failed")
	}
	old := client.current
	if _, err := client.acquire(); !errors.Is(err, ErrRequiredProxy) {
		t.Fatal("required refresh did not fail", err)
	}
	if client.current != old {
		t.Fatal("failed refresh destroyed the previous pool")
	}
	service.Install(prefs.NetworkPreferences{})
	pool, err := client.acquire()
	if err != nil || pool != old {
		t.Fatal("return to cached raw policy rebuilt old pool", err)
	}
	client.release(pool)
}

func TestReadIdleCoversWaitingForInitialHeaders(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer origin.Close()
	client := testClient(t, testService(t, Options{}), Profile{ReadIdleTimeout: 75 * time.Millisecond})
	if _, err := client.Do(testRequest(t, origin.URL)); !errors.Is(err, ErrReadIdle) {
		t.Fatal("initial response wait did not use read timeout", err)
	}
}

func TestServiceCloseEndsDetachedTransportDial(t *testing.T) {
	started, ended, cleanup := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer close(cleanup)
	service := testService(t, Options{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		close(started)
		defer close(ended)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-cleanup:
			return nil, context.Canceled
		}
	}})
	client := testClient(t, service, Profile{})
	request := testRequest(t, "https://origin.synthetic/")
	result := make(chan error, 1)
	go func() { _, err := client.Do(request); result <- err }()
	select {
	case <-started:
	case <-request.Context().Done():
		t.Fatal("dial did not start")
	}
	_ = service.Close()
	select {
	case err := <-result:
		if !errors.Is(err, ErrClosed) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("close did not cancel the request")
	}
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("transport retained a detached dial after close")
	}
}

func TestRequestBodyClosesWhenPolicyRefreshFailsBeforeTransport(t *testing.T) {
	service := testService(t, Options{})
	client := testClient(t, service, Profile{})
	service.Install(prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeCustomRequired})
	body, err := os.CreateTemp(t.TempDir(), "synthetic-upload-")
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	request := testRequest(t, "https://origin.synthetic/upload")
	request.Body = body
	if _, err := client.Do(request); !errors.Is(err, ErrRequiredProxy) {
		t.Fatal(err)
	}
	if _, err := body.Seek(0, io.SeekStart); !errors.Is(err, os.ErrClosed) {
		t.Fatal("request body leaked before transport", err)
	}
}

func TestDefaultHeadersAndExplicitOverrides(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "%q|%q", r.UserAgent(), r.Header.Get("Accept"))
	}))
	defer origin.Close()
	client := testClient(t, testService(t, Options{}), Profile{})
	request := testRequest(t, origin.URL)
	request.Header = nil
	if got := testGetRequest(t, client, request); got != `""|"*/*"` || request.Header != nil {
		t.Fatal("unexpected default headers or input mutation", got)
	}
	request = testRequest(t, origin.URL)
	request.Header.Set("User-Agent", "Synthetic/Caller")
	request.Header.Set("Accept", "application/json")
	if got := testGetRequest(t, client, request); got != `"Synthetic/Caller"|"application/json"` {
		t.Fatal("explicit headers overwritten", got)
	}
}

func TestInjectedRootPoolIsCopiedBeforeClientConstruction(t *testing.T) {
	_, roots := testTLSOrigin(t, func(http.ResponseWriter, *http.Request) {})
	origin, _ := testTLSOrigin(t, func(http.ResponseWriter, *http.Request) { t.Error("late root reached origin") })
	service := testService(t, Options{RootCAs: roots, DialContext: testDialTo(origin.Listener.Addr().String())})
	roots.AddCert(origin.Certificate())
	client := testClient(t, service, Profile{})
	if _, err := client.Do(testRequest(t, "https://origin.synthetic/")); err == nil {
		t.Fatal("caller changed the service's trust roots after construction")
	}
}

func TestUnfollowedRedirectRetainsOriginalHeaderAndBody(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "http://%zz/synthetic")
		w.WriteHeader(302)
		_, _ = io.WriteString(w, "retained synthetic response")
	}))
	defer origin.Close()
	for _, limit := range []int{0, 1} {
		client := testClient(t, testService(t, Options{}), Profile{RedirectLimit: limit})
		response, err := client.Do(testRequest(t, origin.URL))
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != 302 || response.Header.Get("Location") != "http://%zz/synthetic" {
			t.Fatal("redirect adapter changed the response", response.StatusCode, response.Header)
		}
		body, err := ReadBounded(response, 100)
		if err != nil || string(body) != "retained synthetic response" {
			t.Fatal(string(body), err)
		}
	}
}

func TestCloseReleasesPoolsEvenWhenCallerHasNotReadBodies(t *testing.T) {
	canceled := make(chan struct{}, 2)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		canceled <- struct{}{}
	}))
	defer origin.Close()
	service := testService(t, Options{})
	service.Install(prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeNone})
	client := testClient(t, service, Profile{})
	for _, raw := range []string{"", " "} {
		service.Install(prefs.NetworkPreferences{ProxyMode: prefs.ProxyModeNone, ProxyServer: raw})
		response, err := client.Do(testRequest(t, origin.URL))
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
	}
	_ = service.Close()
	for range 2 {
		select {
		case <-canceled:
		case <-time.After(time.Second):
			t.Fatal("close retained an unread network response")
		}
	}
	client.mu.Lock()
	retained, current := len(client.pools), client.current
	client.mu.Unlock()
	if retained != 0 || current != nil {
		t.Fatal("closed client retained response pools", retained)
	}
}
