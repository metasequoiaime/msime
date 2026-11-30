package netx

import (
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	whatwg "github.com/nationallibraryofnorway/whatwg-url/url"
	"golang.org/x/net/http/httpguts"
	"golang.org/x/text/encoding/unicode"
)

type proxyIntercept struct {
	url           *url.URL
	uri           string
	authorization string
}

type systemProxyMatcher struct {
	http, https *proxyIntercept
	exclusions  proxyExclusions
}

func (snapshot systemProxySnapshot) matcher() systemProxyMatcher {
	if snapshot.cgi {
		return systemProxyMatcher{}
	}
	all := parseSystemProxy(snapshot.all)
	httpProxy, httpsProxy := parseSystemProxy(snapshot.http), parseSystemProxy(snapshot.https)
	if httpProxy == nil {
		httpProxy = all
	}
	if httpsProxy == nil {
		httpsProxy = all
	}
	return systemProxyMatcher{http: httpProxy, https: httpsProxy, exclusions: parseProxyExclusions(snapshot.noProxy)}
}

func (matcher systemProxyMatcher) intercept(target *url.URL) *proxyIntercept {
	var proxy *proxyIntercept
	switch target.Scheme {
	case "http":
		proxy = matcher.http
	case "https":
		proxy = matcher.https
	}
	if proxy != nil && matcher.exclusions.contains(target.Hostname()) {
		return nil
	}
	return proxy
}

func parseSystemProxy(raw string) *proxyIntercept {
	if raw == "" {
		return nil
	}
	candidate := raw
	if !strings.Contains(candidate, "://") {
		candidate = "http://" + candidate
	}
	scheme, remainder, _ := strings.Cut(candidate, "://")
	scheme = proxyASCIILower(scheme)
	switch scheme {
	case "http", "https", "socks4", "socks4a", "socks5", "socks5h":
	default:
		return nil
	}
	// 原配置只保留 authority，路径、query 和 fragment 不参与代理地址；完整后缀仍交给 net/url 校验。字符、host:port、百分号和 Unicode 分别使用现有 SDK，不自建通用 URI 解析器。
	authority, suffix := remainder, ""
	if end := strings.IndexAny(remainder, "/?#"); end >= 0 {
		authority, suffix = remainder[:end], remainder[end:]
	}
	if !httpguts.ValidHostHeader(strings.ReplaceAll(authority, "@", "")) {
		return nil
	}
	userinfo, retainedAuthority, hasUser := strings.Cut(authority, "@")
	if !hasUser {
		retainedAuthority = authority
	}
	// http::Authority 的 host 取最后一个 @ 后的部分；认证则取第一个 @ 前的部分，两者不能都换成 net/url 的最后一个分隔符语义。
	address := retainedAuthority
	if at := strings.LastIndexByte(address, '@'); at >= 0 {
		address = address[at+1:]
	}
	canonical := address
	if host, port, err := net.SplitHostPort(address); err == nil {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			// 原 http::Uri 保留端口文本，但 port() 对非 u16 返回 None，原 connector 因而使用协议默认端口。
			defaultPort := "80"
			if scheme == "https" {
				defaultPort = "443"
			}
			canonical = net.JoinHostPort(host, defaultPort)
		}
	}
	parsed, err := url.Parse(scheme + "://" + canonical + suffix)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return nil
	}
	intercept := &proxyIntercept{url: parsed, uri: scheme + "://" + retainedAuthority + "/"}
	if hasUser && (scheme == "http" || scheme == "https") {
		user, password, _ := strings.Cut(userinfo, ":")
		decoder := unicode.UTF8.NewDecoder()
		user, _ = decoder.String(whatwg.PercentDecode(user))
		password, _ = decoder.String(whatwg.PercentDecode(password))
		request := &http.Request{Header: make(http.Header)}
		request.SetBasicAuth(user, password)
		intercept.authorization = request.Header.Get("Authorization")
	}
	parsed.User = nil
	parsed.Path, parsed.RawPath, parsed.RawQuery, parsed.Fragment, parsed.RawFragment = "/", "", "", "", ""
	parsed.ForceQuery = false
	return intercept
}
