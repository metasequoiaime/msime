package weburl

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// The helpers below restate, through this package, each Rust caller's URL decision; the tables hold every URL literal of those callers' Rust tests with the result the Rust test asserts. The real Go ports live with their callers; these only show the decisions are reproducible.

// weburlIsBoundedText is msime_engine_runtime::text::is_bounded_text (crates/engine-runtime/src/text.rs:40): at most maximum bytes and no char::is_control (Unicode Cc, which unicode.IsControl also is).
func weburlIsBoundedText(value string, maximum int) bool {
	return len(value) <= maximum && !strings.ContainsFunc(value, unicode.IsControl)
}

// weburlValidEndpointShape is crates/client-core/src/endpoint.rs:5 valid_endpoint_shape.
func weburlValidEndpointShape(endpoint string, u *URL, expectedScheme string) bool {
	_, authority, found := strings.Cut(endpoint, "://")
	host, hasHost := u.Host()
	_, hasPassword := u.Password()
	_, hasFragment := u.Fragment()
	return u.Scheme() == expectedScheme &&
		found && authority != "" && authority[0] != '/' &&
		hasHost && host != "" &&
		u.Username() == "" &&
		!hasPassword &&
		!hasFragment
}

func TestWeburlValidEndpointShape(t *testing.T) {
	// crates/client-core/src/endpoint.rs:24-40
	for _, c := range []struct {
		endpoint, scheme string
		want             bool
	}{
		{"https://api.example.invalid/v1", "https", true},
		{"wss://asr.example.invalid/stream", "wss", true},
		{"https:///v1", "https", false},
		{"https://user:secret@api.example.invalid/v1", "https", false},
		{"https://api.example.invalid/v1#secret", "https", false},
		{"http://api.example.invalid/v1", "https", false},
		{"https://api.example.invalid/v1", "wss", false},
	} {
		u, err := Parse(c.endpoint)
		if err != nil {
			t.Fatalf("%s: %v", c.endpoint, err)
		}
		if got := weburlValidEndpointShape(c.endpoint, u, c.scheme); got != c.want {
			t.Errorf("%s %s: got %v, want %v", c.endpoint, c.scheme, got, c.want)
		}
	}
	// "https:///v1" parses (the URL Standard skips the extra slash and takes v1 as the host); only the raw-authority test rejects it.
	u, err := Parse("https:///v1")
	if err != nil {
		t.Fatal(err)
	}
	if host, _ := u.Host(); host != "v1" || u.String() != "https://v1/" {
		t.Errorf("https:///v1 parsed as host %q, %q", host, u.String())
	}
}

var weburlRetiredVolcengineModels = [][2]string{
	{"doubao-seed-1.6-flash", "doubao-seed-2-0-mini-260428"},
	{"doubao-seed-1.6", "doubao-seed-2-0-lite-260428"},
}

// weburlVolcengineSuccessorModel is crates/client-core/src/preferences.rs:2553 volcengine_successor_model.
func weburlVolcengineSuccessorModel(endpoint, model string) (string, bool) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint != "" {
		u, err := Parse(endpoint)
		if err != nil {
			return "", false
		}
		host, ok := u.Host()
		if !ok {
			return "", false
		}
		host = strings.ToLower(host)
		if host != "volces.com" && !strings.HasSuffix(host, ".volces.com") {
			return "", false
		}
	}
	model = strings.TrimSpace(model)
	for _, pair := range weburlRetiredVolcengineModels {
		if pair[0] == model {
			return pair[1], true
		}
	}
	return "", false
}

func TestWeburlVolcengineSuccessorModel(t *testing.T) {
	// crates/client-core/src/preferences/tests.rs:1846-1884 (provider "volcengine"; the "custom" provider case never reaches the URL check)
	ark := "https://ark.cn-beijing.volces.com/api/v3/chat/completions"
	for _, c := range []struct {
		endpoint, model, want string
	}{
		{ark, "doubao-seed-1.6-flash", "doubao-seed-2-0-mini-260428"},
		{"", " doubao-seed-1.6 ", "doubao-seed-2-0-lite-260428"},
		{"https://ARK.cn-shanghai.volces.com/api/v3/chat/completions", "doubao-seed-1.6-flash", "doubao-seed-2-0-mini-260428"},
		{ark, "ep-20261105-synthetic", ""},
		{"https://gateway.example/v1/chat/completions", "doubao-seed-1.6-flash", ""},
		{"https://volces.com.example/v1/chat/completions", "doubao-seed-1.6", ""},
	} {
		got, _ := weburlVolcengineSuccessorModel(c.endpoint, c.model)
		if got != c.want {
			t.Errorf("%q %q: got %q, want %q", c.endpoint, c.model, got, c.want)
		}
	}
}

// weburlParseRelayURL is crates/client-core/src/preferences.rs:3635 parse_relay_url (MAX_URL_BYTES 2048 at :3603).
func weburlParseRelayURL(raw string) bool {
	if raw == "" || !weburlIsBoundedText(raw, 2048) {
		return false
	}
	u, err := Parse(raw)
	if err != nil {
		return false
	}
	var shape bool
	switch u.Scheme() {
	case "https":
		shape = weburlValidEndpointShape(raw, u, "https")
	case "http":
		host, _ := u.Host()
		shape = weburlValidEndpointShape(raw, u, "http") && (host == "localhost" || host == "127.0.0.1" || host == "[::1]")
	}
	_, hasQuery := u.Query()
	return shape && !u.CannotBeABase() && !hasQuery
}

func TestWeburlParseRelayURL(t *testing.T) {
	// crates/client-core/src/preferences/tests.rs:9596-9609 (the URL column; the token cases use a valid URL), 8239, 9529 (with a query: rejected)
	for _, c := range []struct {
		url  string
		want bool
	}{
		{"https://relay.example.test", true},
		{"https://relay.example.test/msime/", true},
		{"http://127.0.0.1:8787", true},
		{"http://localhost:8787/msime", true},
		{"http://relay.example.test", false},
		{"https://relay.example.test/?q=1", false},
		{"https://user:secret@relay.example.test", false},
		{"https://relay.example.test#frag", false},
		{"ftp://relay.example.test", false},
		{"", false},
		{"https://relay.example.test/msime", true},
		{"https://relay.example.com/msime?token=secret-value", false},
	} {
		if got := weburlParseRelayURL(c.url); got != c.want {
			t.Errorf("%q: got %v, want %v", c.url, got, c.want)
		}
	}
}

// weburlValidModelMirror is crates/client-core/src/preferences.rs:5076 valid_model_mirror (the empty mirror is accepted before it is called).
func weburlValidModelMirror(mirror string) bool {
	if mirror == "" {
		return true
	}
	rest, ok := strings.CutPrefix(mirror, "https://")
	if len(mirror) > 2048 || strings.ContainsFunc(mirror, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) || !ok || rest == "" || rest[0] == '/' {
		return false
	}
	u, err := Parse(mirror)
	if err != nil {
		return false
	}
	_, hasQuery := u.Query()
	return weburlValidEndpointShape(mirror, u, "https") && !hasQuery
}

func TestWeburlValidModelMirror(t *testing.T) {
	// crates/client-core/src/preferences/tests.rs:2094-2122, 8229
	for _, c := range []struct {
		mirror string
		want   bool
	}{
		{"", true},
		{"https://ghproxy.example.test", true},
		{"https://mirror.example.test/gh/", true},
		{"https://mirror.example.test/", true},
		{"http://ghproxy.example.test", false},
		{"https://", false},
		{"https:///path", false},
		{"https://user:pass@mirror.example.test", false},
		{"https://mirror.example.test?query=unexpected", false},
		{"https://mirror.example.test/#fragment", false},
		{"ghproxy.example.test", false},
		{"https://mirror.example.test/\n", false},
		{"https://mirror example.test", false},
		{"https://" + strings.Repeat("a", 2048), false},
	} {
		if got := weburlValidModelMirror(c.mirror); got != c.want {
			t.Errorf("%q: got %v, want %v", c.mirror, got, c.want)
		}
	}
}

const weburlRedacted = "<redacted>"

// weburlDiagnosticEndpoint is crates/client-core/src/preferences.rs:7309 diagnostic_endpoint.
func weburlDiagnosticEndpoint(endpoint string) string {
	if endpoint == "" {
		return ""
	}
	u, err := Parse(endpoint)
	if err != nil {
		return weburlRedacted
	}
	u.SetUsername("")
	u.SetPassword("")
	u.SetQuery("", false)
	u.SetFragment("", false)
	return u.String()
}

func TestWeburlDiagnosticEndpoint(t *testing.T) {
	// crates/client-core/src/preferences/tests.rs:9521-9557; the rest pins the setters' edge cases against rust-url 2.5.8's lib.rs set_username (:2300), set_password (:2206), set_query (:1637), set_fragment (:1582) and strip_trailing_spaces_from_opaque_path (:388).
	for _, c := range []struct {
		endpoint, want string
	}{
		{"wss://user:pass@asr.example.com:8443/v1/stream?token=secret-value#frag", "wss://asr.example.com:8443/v1/stream"},
		{"https://polish.example.com/chat?key=secret-value", "https://polish.example.com/chat"},
		{"https://secret-value@ai.example.com/v1", "https://ai.example.com/v1"},
		{"not a url secret-value", weburlRedacted},
		{"https://relay.example.com/msime?token=secret-value", "https://relay.example.com/msime"},
		{"", ""},
		{"https://:secret-value@ai.example.com/v1", "https://ai.example.com/v1"},
		{"https://ai.example.com:443/v1?", "https://ai.example.com/v1"},
		{"https://ai.example.com/v1#", "https://ai.example.com/v1"},
		{"HTTPS://AI.Example.COM/a/../v1/^x", "https://ai.example.com/v1/^x"},
		{"https://例子.测试/路径?k=v", "https://xn--fsqu00a.xn--0zwm56d/%E8%B7%AF%E5%BE%84"},
		{"http://user:pass@[::1]:8080/x?y#z", "http://[::1]:8080/x"},
		{"mailto:someone@example.com?subject=secret-value", "mailto:someone@example.com"},
		{"data:space ?query#fragment", "data:space"},
		{"sc:a  ?q", "sc:a"},
		{"sc:a%20?q", "sc:a%20"},
		{"foo://user:pw@host/p?q#f", "foo://host/p"},
		{"file://host/share?q#f", "file://host/share"},
		{"https://xn--pokxncvks.example/", weburlRedacted},
	} {
		if got := weburlDiagnosticEndpoint(c.endpoint); got != c.want {
			t.Errorf("%q: got %q, want %q", c.endpoint, got, c.want)
		}
	}
}

// weburlIsSecureEndpoint is crates/client-core/src/translation.rs:229 is_secure_endpoint (also is_supported_endpoint).
func weburlIsSecureEndpoint(endpoint string) bool {
	if !weburlIsBoundedText(endpoint, 2048) {
		return false
	}
	u, err := Parse(endpoint)
	if err != nil {
		return false
	}
	switch u.Scheme() {
	case "https":
		return weburlValidEndpointShape(endpoint, u, "https")
	case "http":
		_, hasPassword := u.Password()
		_, hasFragment := u.Fragment()
		host, _ := u.Host()
		return u.Username() == "" && !hasPassword && !hasFragment &&
			(host == "localhost" || host == "127.0.0.1" || host == "[::1]" || host == "::1")
	}
	return false
}

func TestWeburlIsSecureEndpoint(t *testing.T) {
	// crates/client-core/src/translation.rs:484-497
	for _, c := range []struct {
		endpoint string
		want     bool
	}{
		{"https://translate.example/api", true},
		{"http://localhost:8080/translate", true},
		{"http://127.0.0.1:8080/translate", true},
		{"http://[::1]:8080/translate", true},
		{"http://translate.example/api", false},
		{"http://localhost.example/api", false},
		{"http://127.0.0.2/api", false},
		{"http://user:secret@localhost/api", false},
		{"http://localhost/api#fragment", false},
		{"ftp://translate.example", false},
		{"https://bad\n.example", false},
		{"https:///api", false},
	} {
		if got := weburlIsSecureEndpoint(c.endpoint); got != c.want {
			t.Errorf("%q: got %v, want %v", c.endpoint, got, c.want)
		}
	}
}

const (
	weburlIssueEmpty      = "请填写完整的接口地址。"
	weburlIssueTooLong    = "接口地址过长。"
	weburlIssueControl    = "接口地址不能包含控制字符。"
	weburlIssueNotHTTP    = "请填写以 http:// 或 https:// 开头的完整接口地址。"
	weburlIssueLeaky      = "接口地址不能包含凭据或片段。"
	weburlIssueRemoteHTTP = "远程翻译服务必须使用 HTTPS；HTTP 仅支持本机回环地址。"
)

// weburlEndpointIssue is crates/client-core/src/translation.rs:256 endpoint_issue.
func weburlEndpointIssue(endpoint string) string {
	if endpoint == "" {
		return weburlIssueEmpty
	}
	if len(endpoint) > 2048 {
		return weburlIssueTooLong
	}
	if strings.ContainsFunc(endpoint, func(r rune) bool { return r <= 0x1f || r == 0x7f }) {
		return weburlIssueControl
	}
	u, err := Parse(endpoint)
	if err != nil {
		return weburlIssueNotHTTP
	}
	password, _ := u.Password()
	fragment, _ := u.Fragment()
	host, _ := u.Host()
	if u.Username() != "" || password != "" || fragment != "" || host == "" {
		return weburlIssueLeaky
	}
	switch {
	case u.Scheme() == "https":
		return ""
	case u.Scheme() == "http" && (host == "localhost" || host == "127.0.0.1" || host == "[::1]"):
		return ""
	case u.Scheme() == "http":
		return weburlIssueRemoteHTTP
	}
	return weburlIssueNotHTTP
}

func TestWeburlEndpointIssue(t *testing.T) {
	// crates/client-core/src/translation.rs:500-546
	for _, c := range []struct {
		endpoint, want string
	}{
		{"", weburlIssueEmpty},
		{"https://a.example/" + strings.Repeat("x", 2048), weburlIssueTooLong},
		{"https://a.example/\u007f", weburlIssueControl},
		{"translate.example", weburlIssueNotHTTP},
		{"https://", weburlIssueNotHTTP},
		{"ftp://translate.example/api", weburlIssueNotHTTP},
		{"https://user@translate.example/api", weburlIssueLeaky},
		{"https://user:secret@translate.example/api", weburlIssueLeaky},
		{"https://translate.example/api#part", weburlIssueLeaky},
		{"mailto:someone@example.com", weburlIssueLeaky},
		{"https://translate.example/api", ""},
		{"https://translate.example/api#", ""},
		{"http://localhost:1188/translate", ""},
		{"http://127.0.0.1/translate", ""},
		{"http://[::1]:1188/translate", ""},
		{"HTTP://LOCALHOST/translate", ""},
		{"http://translate.example/api", weburlIssueRemoteHTTP},
	} {
		if got := weburlEndpointIssue(c.endpoint); got != c.want {
			t.Errorf("%q: got %q, want %q", c.endpoint, got, c.want)
		}
	}
}

// weburlIsDeeplAPIEndpoint is crates/client-core/src/translation.rs:301 is_deepl_api_endpoint.
func weburlIsDeeplAPIEndpoint(endpoint string) bool {
	u, err := Parse(endpoint)
	if err != nil {
		return false
	}
	_, hasPort := u.Port()
	host, _ := u.Host()
	return u.Scheme() == "https" && !hasPort && (host == "api.deepl.com" || host == "api-free.deepl.com")
}

func TestWeburlIsDeeplAPIEndpoint(t *testing.T) {
	// crates/client-core/src/translation.rs:902-920; the :443 case pins the comment at :305.
	for _, c := range []struct {
		endpoint string
		want     bool
	}{
		{"https://api.deepl.com/v2/translate", true},
		{"https://api-free.deepl.com/v2/translate", true},
		{"https://api-free.deepl.com", true},
		{"https://Api-Free.DeepL.com/v2/translate", true},
		{"https://api.deepl.com:443/v2/translate", true},
		{"http://api.deepl.com/v2/translate", false},
		{"https://api.deepl.com.example/v2/translate", false},
		{"https://example.com/api.deepl.com/v2/translate", false},
		{"https://deepl.com/v2/translate", false},
		{"https://www.deepl.com/v2/translate", false},
		{"https://api.deepl.com:8443/v2/translate", false},
		{"https://deeplx.example/v2/translate", false},
		{"not a url", false},
	} {
		if got := weburlIsDeeplAPIEndpoint(c.endpoint); got != c.want {
			t.Errorf("%q: got %v, want %v", c.endpoint, got, c.want)
		}
	}
}

// weburlShouldUseProxy is crates/client-core/src/network.rs:81 should_use_proxy with ProxyMode as "system", "custom" or "none".
func weburlShouldUseProxy(u *URL, mode string, isLocalHost bool) bool {
	if u.Scheme() != "https" || isLocalHost {
		return false
	}
	return mode != "none"
}

func TestWeburlShouldUseProxy(t *testing.T) {
	// crates/client-core/src/network.rs:206-307
	for _, c := range []struct {
		url, mode string
		local     bool
		want      bool
	}{
		{"https://api.example.test/v1", "system", false, true},
		{"http://127.0.0.1:11434/v1", "system", true, false},
		{"https://127.0.0.1:8443/v1", "system", true, false},
		{"https://api.example.test/v1", "custom", false, true},
		{"http://127.0.0.1:11434/v1", "custom", true, false},
		{"https://192.168.1.20:8443/v1", "custom", true, false},
		{"https://api.example.test/v1", "none", false, false},
		{"http://127.0.0.1:11434/v1", "none", true, false},
		{"https://studio.local/v1", "none", true, false},
		{"http://api.example.test/v1", "custom", false, false},
	} {
		u, err := Parse(c.url)
		if err != nil {
			t.Fatalf("%s: %v", c.url, err)
		}
		if got := weburlShouldUseProxy(u, c.mode, c.local); got != c.want {
			t.Errorf("%s %s %v: got %v, want %v", c.url, c.mode, c.local, got, c.want)
		}
	}
}

// weburlNormalizedProxyURL is crates/client-core/src/network.rs:97 normalized_proxy_url (MAX_PROXY_SERVER_BYTES 512 at :13).
func weburlNormalizedProxyURL(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 512 || !weburlIsBoundedText(value, 512) || strings.ContainsAny(value, `\#`) {
		return "", false
	}
	candidate := value
	if !strings.Contains(value, "://") {
		candidate = "http://" + value
	}
	_, rest, _ := strings.Cut(candidate, "://")
	authority := rest
	if index := strings.IndexAny(rest, "/?#"); index >= 0 {
		authority = rest[:index]
	}
	colon := strings.LastIndexByte(authority, ':')
	if colon < 0 {
		return "", false
	}
	port := authority[colon+1:]
	if port == "" || strings.ContainsFunc(port, func(r rune) bool { return r < '0' || r > '9' }) {
		return "", false
	}
	u, err := Parse(candidate)
	if err != nil {
		return "", false
	}
	scheme := u.Scheme()
	effective, hasEffective := u.PortOrKnownDefault()
	_, hasQuery := u.Query()
	if (scheme != "http" && scheme != "https") ||
		!weburlValidEndpointShape(candidate, u, scheme) ||
		!hasEffective || effective == 0 ||
		(u.Path() != "" && u.Path() != "/") ||
		hasQuery ||
		u.CannotBeABase() {
		return "", false
	}
	host, ok := u.Host()
	if !ok {
		return "", false
	}
	return scheme + "://" + host + ":" + strconv.FormatUint(uint64(effective), 10), true
}

func TestWeburlNormalizedProxyURL(t *testing.T) {
	// crates/client-core/src/network.rs:355-385, and the proxy servers of :299-326 (effective_mode keeps "custom" exactly when the server normalizes)
	for _, c := range []struct {
		value, want string
	}{
		{"127.0.0.1:7890", "http://127.0.0.1:7890"},
		{"http://127.0.0.1:7890", "http://127.0.0.1:7890"},
		{"https://proxy.example.test:8443", "https://proxy.example.test:8443"},
		{"proxy.example.test:8080", "http://proxy.example.test:8080"},
		{" [::1]:7890 ", "http://[::1]:7890"},
		{"http://proxy.example.test:80", "http://proxy.example.test:80"},
		{"https://proxy.example.test:443", "https://proxy.example.test:443"},
		{"proxy.example.test:00080", "http://proxy.example.test:80"},
		{"http://[::1]:80", "http://[::1]:80"},
		{"http://proxy.example.test", ""},
		{"https://proxy.example.test", ""},
		{"http://[::1]", ""},
		{"http://proxy.example.test:", ""},
		{"", ""},
		{"127.0.0.1", ""},
		{"127.0.0.1:0", ""},
		{"socks5://127.0.0.1:1080", ""},
		{"http://user:pass@127.0.0.1:7890", ""},
		{"http://127.0.0.1:7890/path", ""},
		{"http://127.0.0.1:7890?x=1", ""},
		{"127.0.0.1:7890#fragment", ""},
		{"http://127.0.0.1:99999", ""},
		{"   ", ""},
		{"not a proxy", ""},
	} {
		got, ok := weburlNormalizedProxyURL(c.value)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%q: got %q %v, want %q", c.value, got, ok, c.want)
		}
	}
}

// weburlVoiceEndpointValid is the endpoint check of crates/client-providers/src/credentials_file.rs:674-688 validate_voice_entry (scheme "wss" for the doubao recognizer, "https" otherwise).
func weburlVoiceEndpointValid(endpoint, scheme string) bool {
	u, err := Parse(endpoint)
	if err != nil {
		return false
	}
	host, hasHost := u.Host()
	_, hasPassword := u.Password()
	_, hasFragment := u.Fragment()
	return u.Scheme() == scheme && hasHost && host != "" && u.Username() == "" && !hasPassword && !hasFragment
}

func TestWeburlVoiceEndpointValid(t *testing.T) {
	// crates/client-providers/src/credentials_file.rs:1496-1505, 1542-1546
	for _, c := range []struct {
		endpoint, scheme string
		want             bool
	}{
		{"https://openspeech.bytedance.com/api/v3/sauc/bigmodel", "wss", false},
		{"wss://openspeech.bytedance.com/api/v3/sauc/bigmodel", "wss", true},
		{"http://api.openai.com/v1/chat/completions", "https", false},
		{"https://user:pass@api.openai.com/v1", "https", false},
		{"https://api.openai.com/v1#x", "https", false},
		{"https://api.openai.com/v1/chat/completions", "https", true},
	} {
		if got := weburlVoiceEndpointValid(c.endpoint, c.scheme); got != c.want {
			t.Errorf("%q %s: got %v, want %v", c.endpoint, c.scheme, got, c.want)
		}
	}
}

// weburlExternalURLIsSafe is crates/settings-host/src/linux_shell.rs:355 external_url_is_safe (MAX_URL_BYTES 4096 at :33).
func weburlExternalURLIsSafe(raw string) bool {
	if len(raw) > 4096 || !weburlIsBoundedText(raw, 4096) {
		return false
	}
	for i := 0; i < len(raw); i++ {
		if b := raw[i]; b <= ' ' || strings.IndexByte("\"'`|<>\\", b) >= 0 {
			return false
		}
	}
	rest, ok := strings.CutPrefix(raw, "https://")
	if !ok || rest == "" || rest[0] == '/' {
		return false
	}
	u, err := Parse(raw)
	if err != nil {
		return false
	}
	host, hasHost := u.Host()
	_, hasPassword := u.Password()
	return u.Scheme() == "https" && hasHost && host != "" && u.Username() == "" && !hasPassword
}

func TestWeburlExternalURLIsSafe(t *testing.T) {
	// crates/settings-host/src/linux_shell.rs:591-637
	for _, c := range []struct {
		url  string
		want bool
	}{
		{"https://msime.app/", true},
		{"https://msime.app", true},
		{"https://msime.app:8443/feedback?title=a%20b&body=c#top", true},
		{"https://[::1]:8443/path", true},
		{"https://例子.测试/路径", true},
		{"http://msime.app/", false},
		{"file:///etc/passwd", false},
		{"mailto:someone@example.com", false},
		{"https:///path", false},
		{"https://user:pass@msime.app/", false},
		{"https://msime.app/a b", false},
		{"https://msime.app/\"", false},
		{"https://msime.app/`id`", false},
		{"https://msime.app:99999/", false},
		{"https://:443/", false},
		{"https://a%zz^b/", false},
		{"https://[::1]8443/", false},
		{"https://[::1/", false},
		{"https://msime.app:80x/", false},
		{"-https://msime.app/", false},
		{"", false},
		{"https://msime.app/" + strings.Repeat("a", 4096), false},
	} {
		if got := weburlExternalURLIsSafe(c.url); got != c.want {
			t.Errorf("%q: got %v, want %v", c.url, got, c.want)
		}
	}
	// The URL-parser half alone, for the cases the string checks let through: these must be what rejects them.
	for _, raw := range []string{"https://msime.app:99999/", "https://:443/", "https://a%zz^b/", "https://[::1]8443/", "https://[::1/", "https://msime.app:80x/"} {
		if _, err := Parse(raw); err == nil {
			t.Errorf("%q parsed; rust-url rejects it", raw)
		}
	}
}

func TestWeburlAccessors(t *testing.T) {
	for _, c := range []struct {
		input                      string
		scheme, host               string
		hasHost                    bool
		port                       string
		knownPort                  string
		username, password         string
		hasPassword                bool
		path, query                string
		hasQuery                   bool
		fragment                   string
		hasFragment, cannotBeABase bool
		serialized                 string
	}{
		{"https://u:p@Example.COM:8443/a/b?c=d#e", "https", "example.com", true, "8443", "8443", "u", "p", true, "/a/b", "c=d", true, "e", true, false, "https://u:p@example.com:8443/a/b?c=d#e"},
		{"https://example.com:443", "https", "example.com", true, "", "443", "", "", false, "/", "", false, "", false, false, "https://example.com/"},
		{"http://[0:0::1]/?#", "http", "[::1]", true, "", "80", "", "", false, "/", "", true, "", true, false, "http://[::1]/?#"},
		{"wss://u:@h/", "wss", "h", true, "", "443", "u", "", false, "/", "", false, "", false, false, "wss://u@h/"},
		{"file:///etc/passwd", "file", "", false, "", "", "", "", false, "/etc/passwd", "", false, "", false, false, "file:///etc/passwd"},
		{"foo://", "foo", "", false, "", "", "", "", false, "", "", false, "", false, false, "foo://"},
		{"foo://h:0/x", "foo", "h", true, "0", "0", "", "", false, "/x", "", false, "", false, false, "foo://h:0/x"},
		{"mailto:a@b?s", "mailto", "", false, "", "", "", "", false, "a@b", "s", true, "", false, true, "mailto:a@b?s"},
		{"data:a ?q", "data", "", false, "", "", "", "", false, "a ", "q", true, "", false, true, "data:a ?q"},
		{"http://0x7f.1/", "http", "127.0.0.1", true, "", "80", "", "", false, "/", "", false, "", false, false, "http://127.0.0.1/"},
	} {
		u, err := Parse(c.input)
		if err != nil {
			t.Fatalf("%s: %v", c.input, err)
		}
		host, hasHost := u.Host()
		password, hasPassword := u.Password()
		query, hasQuery := u.Query()
		fragment, hasFragment := u.Fragment()
		port := ""
		if value, ok := u.Port(); ok {
			port = strconv.Itoa(int(value))
		}
		knownPort := ""
		if value, ok := u.PortOrKnownDefault(); ok {
			knownPort = strconv.Itoa(int(value))
		}
		got := fmt.Sprint(u.Scheme(), "|", host, hasHost, "|", port, "|", knownPort, "|", u.Username(), "|", password, hasPassword, "|", u.Path(), "|", query, hasQuery, "|", fragment, hasFragment, u.CannotBeABase(), "|", u.String())
		want := fmt.Sprint(c.scheme, "|", c.host, c.hasHost, "|", c.port, "|", c.knownPort, "|", c.username, "|", c.password, c.hasPassword, "|", c.path, "|", c.query, c.hasQuery, "|", c.fragment, c.hasFragment, c.cannotBeABase, "|", c.serialized)
		if got != want {
			t.Errorf("%s:\n got %s\nwant %s", c.input, got, want)
		}
	}
}

func TestWeburlSetters(t *testing.T) {
	for _, c := range []struct {
		input string
		apply func(*URL) bool
		ok    bool
		want  string
	}{
		{"https://h/p", func(u *URL) bool { return u.SetUsername("a b@") }, true, "https://a%20b%40@h/p"},
		{"https://h/p", func(u *URL) bool { return u.SetPassword("s:e") }, true, "https://:s%3Ae@h/p"},
		{"https://u:p@h/p", func(u *URL) bool { return u.SetUsername("") }, true, "https://:p@h/p"},
		{"https://u:p@h/p", func(u *URL) bool { return u.SetPassword("") }, true, "https://u@h/p"},
		{"file:///p", func(u *URL) bool { return u.SetUsername("x") }, false, "file:///p"},
		{"file://host/p", func(u *URL) bool { return u.SetPassword("x") }, false, "file://host/p"},
		{"mailto:a@b", func(u *URL) bool { return u.SetUsername("x") }, false, "mailto:a@b"},
		{"foo:///p", func(u *URL) bool { return u.SetUsername("x") }, false, "foo:///p"},
		{"https://h/p", func(u *URL) bool { u.SetQuery("", true); return true }, true, "https://h/p?"},
		{"https://h/p", func(u *URL) bool { u.SetQuery("?a b'", true); return true }, true, "https://h/p??a%20b%27"},
		{"foo://h/p", func(u *URL) bool { u.SetQuery("a'", true); return true }, true, "foo://h/p?a'"},
		{"https://h/p?q#f", func(u *URL) bool { u.SetQuery("", false); return true }, true, "https://h/p#f"},
		{"https://h/p", func(u *URL) bool { u.SetFragment("", true); return true }, true, "https://h/p#"},
		{"https://h/p", func(u *URL) bool { u.SetFragment("#a b", true); return true }, true, "https://h/p##a%20b"},
		{"https://h/p?q#f", func(u *URL) bool { u.SetFragment("", false); return true }, true, "https://h/p?q"},
		{"data:a ?q#f", func(u *URL) bool { u.SetQuery("", false); return true }, true, "data:a #f"},
		{"data:a ?q#f", func(u *URL) bool { u.SetFragment("", false); return true }, true, "data:a ?q"},
		{"data:a ?q", func(u *URL) bool { u.SetQuery("", false); u.SetQuery("z", true); return true }, true, "data:a?z"},
	} {
		u, err := Parse(c.input)
		if err != nil {
			t.Fatalf("%s: %v", c.input, err)
		}
		ok := c.apply(u)
		if ok != c.ok || u.String() != c.want {
			t.Errorf("%s: got %v %q, want %v %q", c.input, ok, u.String(), c.ok, c.want)
		}
	}
}

func TestWeburlConcurrentParse(t *testing.T) {
	inputs := []string{"https://u:p@例子.测试:8443/a^b?c#d", "data:a ?q", "http://[::1]/", "https://xn--pokxncvks/"}
	done := make(chan string)
	for worker := range 8 {
		go func() {
			var failure string
			for i := range 200 {
				input := inputs[(worker+i)%len(inputs)]
				u, err := Parse(input)
				if err != nil {
					continue
				}
				u.SetQuery("", false)
				u.SetFragment("", false)
				if _, ok := u.Query(); ok && failure == "" {
					failure = input
				}
			}
			done <- failure
		}()
	}
	for range 8 {
		if failure := <-done; failure != "" {
			t.Errorf("%s kept its query", failure)
		}
	}
}
