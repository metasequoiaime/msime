package netx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"msime/core/prefs"
)

type httpGoldenProfile struct {
	Endpoint       string `json:"endpoint"`
	UserAgent      string `json:"user_agent"`
	RedirectLimit  int    `json:"redirect_limit"`
	HTTPSOnly      bool   `json:"https_only"`
	TotalTimeoutMS int    `json:"total_timeout_ms"`
}

type httpGoldenStep struct {
	Status   int    `json:"status"`
	Location string `json:"location"`
}

type httpGoldenCase struct {
	ID          string            `json:"id"`
	URL         string            `json:"url"`
	Method      string            `json:"method"`
	Body        *string           `json:"body,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Profile     httpGoldenProfile `json:"profile"`
	Mode        string            `json:"mode"`
	Server      string            `json:"server"`
	Environment map[string]string `json:"environment,omitempty"`
	TrustTLS    bool              `json:"trust_tls"`
	CAAsLeaf    bool              `json:"ca_as_leaf"`
	Encoded     bool              `json:"encoded"`
	Steps       []httpGoldenStep  `json:"steps,omitempty"`
}

type httpGoldenRequest struct {
	At               string      `json:"at"`
	Method           string      `json:"method"`
	Host             string      `json:"host"`
	Target           string      `json:"target"`
	RawTarget        string      `json:"raw_target"`
	Headers          http.Header `json:"headers"`
	Body             string      `json:"body"`
	TransferEncoding []string    `json:"transfer_encoding,omitempty"`
}

type httpGoldenResult struct {
	Error    string              `json:"error"`
	Status   *int                `json:"status"`
	Body     string              `json:"body"`
	Requests []httpGoldenRequest `json:"requests"`
}

type httpGoldenRecord struct {
	Input  httpGoldenCase   `json:"input"`
	Result httpGoldenResult `json:"result"`
}

type httpGoldenFile struct {
	Format              int                          `json:"format"`
	Reqwest             string                       `json:"reqwest"`
	SHA256              map[string]string            `json:"sha256"`
	NativeConfirmations map[string]map[string]string `json:"native_confirmations"`
	Records             []httpGoldenRecord           `json:"records"`
}

func httpGoldenCases() []httpGoldenCase {
	base := func(id string) httpGoldenCase {
		return httpGoldenCase{ID: id, URL: "$HTTP_ORIGIN/start", Method: "GET", Mode: "none", Profile: httpGoldenProfile{TotalTimeoutMS: 2000}}
	}
	var cases []httpGoldenCase
	add := func(id string, modify func(*httpGoldenCase)) {
		row := base(id)
		if modify != nil {
			modify(&row)
		}
		cases = append(cases, row)
	}
	add("default-headers", nil)
	add("profile-agent", func(row *httpGoldenCase) { row.Profile.UserAgent = "Synthetic/Profile" })
	add("header-overrides", func(row *httpGoldenCase) {
		row.Profile.UserAgent = "Synthetic/Profile"
		row.Headers = map[string]string{"User-Agent": "Synthetic/Caller", "Accept": "application/json"}
	})
	add("encoded-body-remains-raw", func(row *httpGoldenCase) { row.Encoded = true })
	add("json-post", func(row *httpGoldenCase) {
		row.Method = "POST"
		body := `{"text":"synthetic"}`
		row.Body = &body
		row.Headers = map[string]string{"Content-Type": "application/json"}
	})
	add("explicit-empty-get-body", func(row *httpGoldenCase) { body := ""; row.Body = &body })
	for _, status := range []int{301, 302, 303, 307, 308} {
		add(fmt.Sprintf("post-redirect-%d", status), func(row *httpGoldenCase) {
			row.Method = "POST"
			body := "synthetic-body"
			row.Body = &body
			row.Headers = map[string]string{"Content-Type": "application/synthetic", "Content-Encoding": "synthetic"}
			row.Profile.RedirectLimit = 2
			row.Steps = []httpGoldenStep{{Status: status, Location: "$HTTP_ORIGIN/final"}}
		})
	}
	add("head-303", func(row *httpGoldenCase) {
		row.Method = "HEAD"
		row.Profile.RedirectLimit = 2
		row.Steps = []httpGoldenStep{{Status: 303, Location: "$HTTP_ORIGIN/final"}}
	})
	add("credential-redirect-stops", func(row *httpGoldenCase) {
		row.Headers = map[string]string{"Authorization": "Bearer synthetic"}
		row.Steps = []httpGoldenStep{{Status: 302, Location: "$HTTP_ORIGIN/trap"}}
	})
	add("exactly-two-hops", func(row *httpGoldenCase) {
		row.Profile.RedirectLimit = 2
		row.Steps = []httpGoldenStep{{302, "$HTTP_ORIGIN/second"}, {302, "$HTTP_ORIGIN/final"}}
	})
	add("third-hop-refused", func(row *httpGoldenCase) {
		row.Profile.RedirectLimit = 2
		row.Steps = []httpGoldenStep{{302, "$HTTP_ORIGIN/second"}, {302, "$HTTP_ORIGIN/third"}, {302, "$HTTP_ORIGIN/trap"}}
	})
	add("redirect-invalid-location", func(row *httpGoldenCase) {
		row.Profile.RedirectLimit = 2
		row.Steps = []httpGoldenStep{{302, "http://%zz/invalid"}}
	})
	add("redirect-unsupported-scheme", func(row *httpGoldenCase) {
		row.Profile.RedirectLimit = 2
		row.Steps = []httpGoldenStep{{302, "ftp://origin.synthetic/trap"}}
	})
	add("referer-updated-per-hop", func(row *httpGoldenCase) {
		row.Profile.RedirectLimit = 2
		row.Headers = map[string]string{"Referer": "https://initial.synthetic/"}
		row.Steps = []httpGoldenStep{{302, "$HTTP_ORIGIN/second"}, {302, "$HTTP_ORIGIN/final"}}
	})
	add("trusted-tls", func(row *httpGoldenCase) {
		row.URL = "$PUBLIC_TLS/start"
		row.TrustTLS = true
		row.Profile.HTTPSOnly = true
	})
	add("untrusted-tls", func(row *httpGoldenCase) { row.URL = "$PUBLIC_TLS/start" })
	add("ca-as-tls-leaf", func(row *httpGoldenCase) { row.URL = "$PUBLIC_TLS/start"; row.TrustTLS = true; row.CAAsLeaf = true })
	add("https-only-initial-http", func(row *httpGoldenCase) { row.Profile.HTTPSOnly = true })
	add("https-only-fixed-http", func(row *httpGoldenCase) { row.Profile.HTTPSOnly = true; row.Profile.Endpoint = "$HTTP_ORIGIN" })
	add("https-only-downgrade", func(row *httpGoldenCase) {
		row.URL = "$PUBLIC_TLS/start"
		row.TrustTLS = true
		row.Profile.HTTPSOnly = true
		row.Profile.RedirectLimit = 2
		row.Steps = []httpGoldenStep{{302, "$HTTP_ORIGIN/trap"}}
	})
	for _, kind := range []string{"subdomain", "port", "return"} {
		add("sensitive-redirect-"+kind, func(row *httpGoldenCase) {
			row.URL = "$PUBLIC_TLS/start"
			row.TrustTLS = true
			row.Profile.RedirectLimit = 3
			row.Headers = map[string]string{"Authorization": "Bearer synthetic", "Cookie": "synthetic=value", "Cookie2": "synthetic=value", "Proxy-Authorization": "Basic c3ludGhldGljOnByb3h5", "WWW-Authenticate": "Synthetic"}
			next := "$CHILD_TLS/final"
			if kind == "port" {
				next = "$OTHER_PORT_TLS/final"
			}
			if kind == "return" {
				next = "$OTHER_TLS/second"
			}
			row.Steps = []httpGoldenStep{{302, next}}
			if kind == "return" {
				row.Steps = append(row.Steps, httpGoldenStep{302, "$PUBLIC_TLS/final"})
			}
		})
	}
	add("required-generic-unavailable", func(row *httpGoldenCase) { row.Mode = "custom_required" })
	add("required-fixed-local-direct", func(row *httpGoldenCase) { row.Mode = "custom_required"; row.Profile.Endpoint = "$HTTP_ORIGIN" })
	add("system-generic-http-proxy", func(row *httpGoldenCase) {
		row.Mode = "system"
		row.Environment = map[string]string{"HTTP_PROXY": "$PROXY"}
	})
	add("system-fixed-local-direct", func(row *httpGoldenCase) {
		row.Mode = "system"
		row.Profile.Endpoint = "$HTTP_ORIGIN"
		row.Environment = map[string]string{"HTTP_PROXY": "$PROXY"}
	})
	add("custom-plain-direct", func(row *httpGoldenCase) { row.Mode = "custom"; row.Server = "$PROXY" })
	add("custom-invalid-falls-to-system", func(row *httpGoldenCase) {
		row.Mode = "custom"
		row.Server = "invalid synthetic proxy"
		row.Environment = map[string]string{"HTTP_PROXY": "$PROXY"}
	})
	add("system-cgi-direct", func(row *httpGoldenCase) {
		row.Mode = "system"
		row.Environment = map[string]string{"HTTP_PROXY": "$PROXY", "REQUEST_METHOD": "GET"}
	})
	add("system-http-proxy-basic-auth", func(row *httpGoldenCase) {
		row.Mode = "system"
		row.Environment = map[string]string{"HTTP_PROXY": "$AUTH_PROXY"}
		row.Headers = map[string]string{"Authorization": "Bearer synthetic-origin"}
	})
	add("explicit-empty-head-body", func(row *httpGoldenCase) { row.Method = "HEAD"; body := ""; row.Body = &body })
	add("explicit-empty-get-redirect", func(row *httpGoldenCase) {
		body := ""
		row.Body = &body
		row.Profile.RedirectLimit = 1
		row.Steps = []httpGoldenStep{{302, "$HTTP_ORIGIN/final"}}
	})
	add("referer-downgrade", func(row *httpGoldenCase) {
		row.URL = "$PUBLIC_TLS/start"
		row.TrustTLS = true
		row.Headers = map[string]string{"Referer": "https://initial.synthetic/"}
		row.Profile.RedirectLimit = 1
		row.Steps = []httpGoldenStep{{302, "$HTTP_ORIGIN/final"}}
	})
	add("redirect-host-space", func(row *httpGoldenCase) {
		row.Profile.RedirectLimit = 1
		row.Steps = []httpGoldenStep{{302, "http://invalid host.synthetic/path"}}
	})
	add("redirect-relative-invalid-percent", func(row *httpGoldenCase) { row.Profile.RedirectLimit = 1; row.Steps = []httpGoldenStep{{302, "/%zz"}} })
	add("redirect-relative-backslash", func(row *httpGoldenCase) { row.Profile.RedirectLimit = 1; row.Steps = []httpGoldenStep{{302, "/a\\b"}} })
	add("redirect-relative-caret", func(row *httpGoldenCase) { row.Profile.RedirectLimit = 1; row.Steps = []httpGoldenStep{{302, "/a^b"}} })
	add("redirect-url-credentials", func(row *httpGoldenCase) {
		row.Profile.RedirectLimit = 1
		row.Steps = []httpGoldenStep{{302, "http://synthetic:redirect@$HTTP_AUTHORITY/final"}}
	})
	add("redirect-fragment", func(row *httpGoldenCase) {
		row.Profile.RedirectLimit = 1
		row.Steps = []httpGoldenStep{{302, "$HTTP_ORIGIN/final#synthetic-fragment"}}
	})
	add("system-proxy-relative-caret", func(row *httpGoldenCase) {
		row.Mode = "system"
		row.Environment = map[string]string{"HTTP_PROXY": "$PROXY"}
		row.Profile.RedirectLimit = 1
		row.Steps = []httpGoldenStep{{302, "/a^b"}}
	})
	return cases
}

type httpGoldenFixture struct {
	expand    *strings.Replacer
	normalize *strings.Replacer
	rootPEM   string
	options   Options
	mu        sync.Mutex
	requests  []httpGoldenRequest
}

func newHTTPGoldenFixture(t *testing.T, row httpGoldenCase) *httpGoldenFixture {
	t.Helper()
	fixture := new(httpGoldenFixture)
	handler := func(at string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
			if err != nil {
				t.Error(err)
				return
			}
			fixture.mu.Lock()
			index := len(fixture.requests)
			headers := r.Header.Clone()
			for key, values := range headers {
				for i, value := range values {
					headers[key][i] = fixture.normalize.Replace(value)
				}
			}
			fixture.requests = append(fixture.requests, httpGoldenRequest{At: at, Method: r.Method, Host: fixture.normalize.Replace(r.Host), Target: fixture.normalize.Replace(r.URL.RequestURI()), RawTarget: fixture.normalize.Replace(r.RequestURI), Headers: headers, Body: string(body), TransferEncoding: r.TransferEncoding})
			fixture.mu.Unlock()
			if index < len(row.Steps) {
				step := row.Steps[index]
				w.Header().Set("Location", fixture.expand.Replace(step.Location))
				w.WriteHeader(step.Status)
				return
			}
			if at == "proxy" {
				_, _ = io.WriteString(w, "proxied")
				return
			}
			if row.Encoded {
				w.Header().Set("Content-Encoding", "gzip")
			}
			_, _ = io.WriteString(w, "synthetic-response")
		}
	}
	plain := httptest.NewServer(handler("origin"))
	t.Cleanup(plain.Close)
	secure, roots := testTLSOriginWithCA(t, handler("origin"), row.CAAsLeaf)
	other := httptest.NewUnstartedServer(handler("origin"))
	other.TLS = secure.TLS.Clone()
	other.StartTLS()
	t.Cleanup(other.Close)
	proxy := httptest.NewServer(handler("proxy"))
	t.Cleanup(proxy.Close)
	_, port, _ := net.SplitHostPort(secure.Listener.Addr().String())
	_, otherPort, _ := net.SplitHostPort(other.Listener.Addr().String())
	pairs := []string{
		"$HTTP_ORIGIN", plain.URL, "$HTTP_AUTHORITY", plain.Listener.Addr().String(),
		"$PUBLIC_TLS", "https://origin.synthetic:" + port, "$CHILD_TLS", "https://child.origin.synthetic:" + port, "$OTHER_TLS", "https://other.synthetic:" + port,
		"$OTHER_PORT_TLS", "https://origin.synthetic:" + otherPort,
		"$TLS_AUTHORITY", "origin.synthetic:" + port, "$CHILD_AUTHORITY", "child.origin.synthetic:" + port, "$OTHER_AUTHORITY", "other.synthetic:" + port, "$OTHER_PORT_AUTHORITY", "origin.synthetic:" + otherPort,
		"$PROXY", proxy.URL, "$AUTH_PROXY", "http://synthetic:proxy@" + proxy.Listener.Addr().String(), "$PROXY_AUTHORITY", proxy.Listener.Addr().String(),
	}
	fixture.expand = strings.NewReplacer(pairs...)
	reverse := make([]string, len(pairs))
	for i := 0; i < len(pairs); i += 2 {
		reverse[i], reverse[i+1] = pairs[i+1], pairs[i]
	}
	fixture.normalize = strings.NewReplacer(reverse...)
	chain := secure.TLS.Certificates[0].Certificate
	fixture.rootPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: chain[len(chain)-1]}))
	fixture.options = Options{
		LookupEnv: func(key string) (string, bool) {
			value, ok := row.Environment[key]
			return fixture.expand.Replace(value), ok
		},
		SystemProxy: func() (string, string, string) { return "", "", "" },
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			if strings.HasSuffix(host, ".synthetic") {
				address = net.JoinHostPort("127.0.0.1", port)
			}
			return new(net.Dialer).DialContext(ctx, network, address)
		},
	}
	if row.TrustTLS {
		fixture.options.RootCAs = roots
	}
	return fixture
}

func (fixture *httpGoldenFixture) finish(result httpGoldenResult) httpGoldenResult {
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	result.Body = fixture.normalize.Replace(result.Body)
	result.Requests = append([]httpGoldenRequest{}, fixture.requests...)
	return result
}

func runHTTPGoldenGo(t *testing.T, row httpGoldenCase) httpGoldenResult {
	t.Helper()
	fixture := newHTTPGoldenFixture(t, row)
	service := testService(t, fixture.options)
	mode := prefs.ProxyModeSystem
	switch row.Mode {
	case "none":
		mode = prefs.ProxyModeNone
	case "custom":
		mode = prefs.ProxyModeCustom
	case "custom_required":
		mode = prefs.ProxyModeCustomRequired
	}
	service.Install(prefs.NetworkPreferences{ProxyMode: mode, ProxyServer: fixture.expand.Replace(row.Server)})
	profile := Profile{Endpoint: fixture.expand.Replace(row.Profile.Endpoint), UserAgent: row.Profile.UserAgent, RedirectLimit: row.Profile.RedirectLimit, HTTPSOnly: row.Profile.HTTPSOnly, TotalTimeout: time.Duration(row.Profile.TotalTimeoutMS) * time.Millisecond}
	client, err := service.Client(profile)
	if err != nil {
		return fixture.finish(httpGoldenResult{Error: "build"})
	}
	var body io.Reader
	if row.Body != nil {
		body = strings.NewReader(*row.Body)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, row.Method, fixture.expand.Replace(row.URL), body)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range row.Headers {
		request.Header.Set(name, value)
	}
	response, err := client.Do(request)
	if err != nil {
		return fixture.finish(httpGoldenResult{Error: "send"})
	}
	status := response.StatusCode
	data, err := ReadBounded(response, 4096)
	if err != nil {
		return fixture.finish(httpGoldenResult{Error: "read", Status: &status})
	}
	return fixture.finish(httpGoldenResult{Status: &status, Body: string(data)})
}

func runHTTPGoldenRust(t *testing.T, oracle string, row httpGoldenCase) httpGoldenResult {
	t.Helper()
	fixture := newHTTPGoldenFixture(t, row)
	profile := row.Profile
	profile.Endpoint = fixture.expand.Replace(profile.Endpoint)
	input := map[string]any{"profile": profile, "network": map[string]string{"mode": row.Mode, "server": fixture.expand.Replace(row.Server)}, "url": fixture.expand.Replace(row.URL), "method": row.Method, "headers": row.Headers}
	if row.Body != nil {
		input["body"] = *row.Body
	}
	if row.TrustTLS {
		input["root_pem"] = fixture.rootPEM
	}
	input["resolve"] = map[string]string{"origin.synthetic": strings.TrimPrefix(fixture.expand.Replace("$HTTP_ORIGIN"), "http://"), "child.origin.synthetic": strings.TrimPrefix(fixture.expand.Replace("$HTTP_ORIGIN"), "http://"), "other.synthetic": strings.TrimPrefix(fixture.expand.Replace("$HTTP_ORIGIN"), "http://")}
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, oracle)
	command.Stdin = bytes.NewReader(data)
	command.Env = []string{"PATH=" + os.Getenv("PATH")}
	for key, value := range row.Environment {
		command.Env = append(command.Env, key+"="+fixture.expand.Replace(value))
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		t.Fatalf("%s: original Rust failed: %v: %s", row.ID, err, stderr.String())
	}
	var result httpGoldenResult
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatal(err)
	}
	return fixture.finish(result)
}

func httpGoldenHash(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func httpGoldenDigestEnv(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != sha256.Size {
		t.Fatal("recording requires an already verified rlib SHA-256", name)
	}
	return value
}

func TestRecordLegacyHTTP(t *testing.T) {
	oracle, output := os.Getenv("MSIME_NETX_HTTP_ORACLE"), os.Getenv("MSIME_NETX_HTTP_OUTPUT")
	if oracle == "" || output == "" {
		t.Skip("explicit legacy HTTP recording only")
	}
	if !filepath.IsAbs(oracle) || !filepath.IsAbs(output) {
		t.Fatal("recording paths must be absolute")
	}
	fixture := httpGoldenFile{Format: 1, Reqwest: "0.12.28", SHA256: map[string]string{
		"oracle": httpGoldenHash(t, oracle), "source": httpGoldenHash(t, "../../tools/netx-golden/http_client.rs"), "proxy_source": httpGoldenHash(t, "../../crates/client-services/src/proxy.rs"),
		"network_source": httpGoldenHash(t, "../../crates/client-core/src/network.rs"),
		"reqwest_rlib":   httpGoldenDigestEnv(t, "MSIME_NETX_HTTP_REQWEST_SHA256"), "core_rlib": httpGoldenDigestEnv(t, "MSIME_NETX_HTTP_CORE_SHA256"),
	}}
	for _, row := range httpGoldenCases() {
		t.Run(row.ID, func(t *testing.T) {
			fixture.Records = append(fixture.Records, httpGoldenRecord{Input: row, Result: runHTTPGoldenRust(t, oracle, row)})
		})
	}
	fixture.NativeConfirmations = map[string]map[string]string{runtime.GOOS: fixture.SHA256}
	data, err := json.MarshalIndent(fixture, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestHTTPMatchesRecordedLegacyRequestsAndOutcomes(t *testing.T) {
	data, err := os.ReadFile("testdata/http-client.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture httpGoldenFile
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Format != 1 || fixture.Reqwest != "0.12.28" || fixture.SHA256["source"] != httpGoldenHash(t, "../../tools/netx-golden/http_client.rs") {
		t.Fatal("legacy HTTP provenance changed")
	}
	if len(fixture.NativeConfirmations) != 2 {
		t.Fatal("both native HTTP recordings are required")
	}
	for _, platform := range []string{"darwin", "linux"} {
		proof := fixture.NativeConfirmations[platform]
		if proof["source"] != fixture.SHA256["source"] {
			t.Fatal("native HTTP recording source differs", platform)
		}
		for _, key := range []string{"oracle", "source", "proxy_source", "network_source", "reqwest_rlib", "core_rlib"} {
			digest, err := hex.DecodeString(proof[key])
			if err != nil || len(digest) != sha256.Size {
				t.Fatal("native HTTP recording lacks provenance", platform, key)
			}
		}
	}
	cases := httpGoldenCases()
	if len(fixture.Records) != len(cases) {
		t.Fatal("legacy HTTP case count changed")
	}
	for i, row := range cases {
		t.Run(row.ID, func(t *testing.T) {
			if !reflect.DeepEqual(row, fixture.Records[i].Input) {
				t.Fatal("legacy HTTP inputs changed")
			}
			got := runHTTPGoldenGo(t, row)
			if !reflect.DeepEqual(got, fixture.Records[i].Result) {
				actual, _ := json.MarshalIndent(got, "", "  ")
				expected, _ := json.MarshalIndent(fixture.Records[i].Result, "", "  ")
				t.Fatalf("HTTP behavior differs\nactual: %s\nlegacy: %s", actual, expected)
			}
		})
	}
}
