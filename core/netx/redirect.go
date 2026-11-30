package netx

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	whatwg "github.com/nationallibraryofnorway/whatwg-url/url"
	"msime/core/base/weburl"
)

var redirectURLParser = whatwg.NewParser(whatwg.WithPathPercentEncodeSet(whatwg.PathPercentEncodeSet.Clear('^')))

type redirectTransport struct{ base *http.Transport }

// RoundTrip 保留原 tower-http 的「不可解析 Location 返回原响应」语义。只用成熟 URL 库判断可解析性，既不重新实现 HTTP，也不把 Go Client 的解析错误当成旧客户端错误。
func (transport redirectTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	send := request
	if request.URL.Opaque != "" {
		proxied := false
		if request.URL.Scheme == "http" && transport.base.Proxy != nil {
			proxy, err := transport.base.Proxy(request)
			if err != nil {
				return nil, err
			}
			proxied = proxy != nil
		}
		if !proxied {
			// URL.RequestURI 会把以 // 开头的 Opaque 写成 absolute-form；直连及 TLS 隧道只取同一 SDK 已序列化的路径与 query。代理请求保留完整 Opaque。
			send = request.Clone(request.Context())
			target := *request.URL
			target.Opaque = strings.TrimPrefix(request.URL.Opaque, "//"+request.URL.Host)
			send.URL = &target
		}
	}
	response, err := transport.base.RoundTrip(send)
	if err != nil {
		return response, err
	}
	response.Request = request
	switch response.StatusCode {
	case 301, 302, 303, 307, 308:
	default:
		return response, nil
	}
	location := response.Header.Get("Location")
	if location == "" {
		return response, nil
	}
	valid := utf8.ValidString(location)
	var resolved *whatwg.Url
	var canonical *weburl.URL
	if valid {
		resolved, err = redirectURLParser.ParseRef(request.URL.String(), location)
		valid = err == nil
		if valid {
			canonical, err = weburl.Parse(resolved.String())
			valid = err == nil
		}
	}
	if !valid {
		// Go 在调用 CheckRedirect 前解析 Location；暂时移出供它查找的键，返回业务前原样恢复，不能丢掉服务器响应头。
		response.Body = &stoppedRedirectBody{ReadCloser: response.Body, location: response.Header.Values("Location")}
		response.Header.Del("Location")
	} else if candidate, err := request.URL.Parse(location); err != nil || candidate.String() != canonical.String() {
		target, err := url.Parse(canonical.String())
		forClient := canonical.String()
		if err != nil || target.String() != canonical.String() {
			// WHATWG/rust-url 保留无效的路径百分号；net/url 的公开 Opaque 字段保留该请求目标，HTTP 的编码与发送仍由标准 Transport 完成。
			target = &url.URL{Scheme: canonical.Scheme(), Host: resolved.Host(), Opaque: strings.TrimPrefix(resolved.Href(true), resolved.Protocol())}
			forClient = (&url.URL{Scheme: target.Scheme, Host: target.Host, Path: "/"}).String()
		}
		response.Body = &stoppedRedirectBody{ReadCloser: response.Body, location: response.Header.Values("Location"), target: target}
		response.Header.Set("Location", forClient)
	}
	return response, nil
}

type stoppedRedirectBody struct {
	io.ReadCloser
	location []string
	target   *url.URL
}
