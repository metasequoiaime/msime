package account

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	whatwg "github.com/nationallibraryofnorway/whatwg-url/url"
	"golang.org/x/net/http/httpguts"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/base/weburl"
	"msime/core/netx"
)

const (
	accountOrigin = "https://api.msime.app"
	maxJSONBytes  = 1024 * 1024
	maxErrorBytes = 4096
)

// BackendClient 的连接池属于调用方明确传入的 core 网络拥有者；令牌只放在单次请求上。
type BackendClient struct {
	http    *netx.Client
	origin  *weburl.URL
	network *netx.Service
}

var accountURLParser = whatwg.NewParser(whatwg.WithPathPercentEncodeSet(whatwg.PathPercentEncodeSet.Clear('^')))

func NewClient(network *netx.Service) (*BackendClient, error) {
	return newClient(network, accountOrigin, false, DefaultUserAgent)
}

func NewClientWithUserAgent(network *netx.Service, agent string) (*BackendClient, error) {
	if !ValidClientAgent(agent) {
		return nil, Invalid
	}
	return newClient(network, accountOrigin, false, agent)
}

func newClient(network *netx.Service, origin string, allowHTTPLoopback bool, agent string) (*BackendClient, error) {
	parsed, err := weburl.Parse(origin)
	if err != nil {
		return nil, Invalid
	}
	host, _ := parsed.Host()
	_, password := parsed.Password()
	_, query := parsed.Query()
	_, fragment := parsed.Fragment()
	validScheme := parsed.Scheme() == "https" || allowHTTPLoopback && parsed.Scheme() == "http" && host == "127.0.0.1"
	if !validScheme || parsed.CannotBeABase() || parsed.Username() != "" || password || query || fragment {
		return nil, Invalid
	}
	endpoint := (&url.URL{Scheme: parsed.Scheme(), Host: parsedHost(parsed)}).String()
	client, err := network.Client(netx.Profile{Endpoint: endpoint, UserAgent: agent, TotalTimeout: 30 * time.Second})
	if err != nil {
		return nil, Unavailable
	}
	return &BackendClient{http: client, origin: parsed, network: network}, nil
}

func (c *BackendClient) Close() error { return c.http.Close() }

func parsedHost(origin *weburl.URL) string {
	host, _ := origin.Host()
	if port, ok := origin.Port(); ok {
		host += ":" + strconv.FormatUint(uint64(port), 10)
	}
	return host
}

type requestPolicy struct {
	requestLimit  int
	responseLimit int
	timeout       time.Duration
	accept        string
}

func jsonPolicy() requestPolicy {
	return requestPolicy{requestLimit: maxJSONBytes, responseLimit: maxJSONBytes, timeout: 30 * time.Second, accept: "application/json"}
}

func (c *BackendClient) requestURL(path string, strict bool) (*url.URL, error) {
	if !strings.HasPrefix(path, "/v1/") || strings.ContainsRune(path, '\\') {
		return nil, Invalid
	}
	joined, err := accountURLParser.ParseRef(c.origin.String(), path)
	if err != nil {
		return nil, Invalid
	}
	canonical, err := weburl.Parse(joined.String())
	if err != nil {
		return nil, Invalid
	}
	host, _ := canonical.Host()
	originHost, _ := c.origin.Host()
	port, _ := canonical.PortOrKnownDefault()
	originPort, _ := c.origin.PortOrKnownDefault()
	_, password := canonical.Password()
	_, fragment := canonical.Fragment()
	if canonical.Scheme() != c.origin.Scheme() || host != originHost || port != originPort || strict && (canonical.Username() != "" || password || fragment) {
		return nil, Invalid
	}
	target, err := url.Parse(canonical.String())
	if err == nil && target.String() == canonical.String() {
		return target, nil
	}
	// WHATWG 保留路径中的无效百分号和 ^；通过公开 Opaque 字段交给标准 HTTP Transport，不另写 URI 或 HTTP 编码器。
	target = &url.URL{Scheme: canonical.Scheme(), Host: joined.Host(), Opaque: strings.TrimPrefix(joined.Href(true), joined.Protocol())}
	return target, nil
}

func (c *BackendClient) prepare(ctx context.Context, method, path string, token *string, body []byte, policy requestPolicy) (*http.Request, error) {
	if len(body) > policy.requestLimit || token != nil && (*token == "" || strings.ContainsFunc(*token, unicode.IsSpace)) {
		return nil, Invalid
	}
	target, err := c.requestURL(path, true)
	if err != nil {
		return nil, err
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(bytes.Clone(body))
	}
	// NewRequest 初始化 Host、长度和可重放正文；WHATWG 已验证的目标单独赋值，避免 net/url 再解析并拒绝 Opaque 保留的百分号。
	request, err := http.NewRequestWithContext(ctx, method, (&url.URL{Scheme: target.Scheme, Host: target.Host}).String(), reader)
	if err != nil {
		return nil, Invalid
	}
	request.URL = target
	request.Header.Set("Accept", policy.accept)
	if token != nil {
		request.Header.Set("Authorization", "Bearer "+*token)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	return request, nil
}

func (c *BackendClient) send(request *http.Request, timeout time.Duration) (*http.Response, error) {
	for _, values := range request.Header {
		for _, value := range values {
			if !httpguts.ValidHeaderFieldValue(value) {
				if request.Body != nil {
					_ = request.Body.Close()
				}
				return nil, Failure{Err: Invalid}
			}
		}
	}
	response, err := c.http.DoWithTimeout(request, timeout)
	if err != nil {
		if errors.Is(err, netx.ErrRequiredProxy) {
			return nil, Failure{Err: Unavailable}
		}
		return nil, NetworkFailure()
	}
	return response, nil
}

func (c *BackendClient) request(ctx context.Context, method, path string, token *string, body []byte, policy requestPolicy) ([]byte, error) {
	request, err := c.prepare(ctx, method, path, token, body, policy)
	if err != nil {
		return nil, err
	}
	response, err := c.send(request, policy.timeout)
	if err != nil {
		return nil, Unavailable
	}
	data, err := readDetailedResponse(response, policy.responseLimit)
	if failure, ok := err.(Failure); ok {
		return nil, failure.Err
	}
	return data, err
}

func (c *BackendClient) requestDetailed(ctx context.Context, method, path string, token *string, body []byte, policy requestPolicy) ([]byte, error) {
	if len(body) > policy.requestLimit {
		return nil, TooLarge()
	}
	request, err := c.prepare(ctx, method, path, token, body, policy)
	if err != nil {
		return nil, Failure{Err: err.(Error)}
	}
	response, err := c.send(request, policy.timeout)
	if err != nil {
		return nil, err
	}
	return readDetailedResponse(response, policy.responseLimit)
}

func readDetailedResponse(response *http.Response, limit int) ([]byte, error) {
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var retry *string
		if value := response.Header.Get("Retry-After"); asciiHeader(value) {
			retry = &value
		}
		body, err := netx.ReadBounded(response, maxErrorBytes)
		if err != nil {
			body = nil
		}
		return nil, FailureFromHTTPResponse(uint16(response.StatusCode), body, retry)
	}
	if response.ContentLength > int64(limit) {
		_ = response.Body.Close()
		return nil, Failure{Err: Unavailable}
	}
	body, err := netx.ReadBounded(response, int64(limit))
	if err != nil {
		return nil, Failure{Err: Unavailable}
	}
	return body, nil
}

func asciiHeader(value string) bool {
	for i := range len(value) {
		if value[i] > '~' || value[i] < ' ' && value[i] != '\t' {
			return false
		}
	}
	return true
}

func requestJSON[T any](ctx context.Context, c *BackendClient, method, path string, token *string, body any, policy requestPolicy, detailed bool) (T, error) {
	var value T
	var data []byte
	var err error
	if body != nil {
		data, err = sjson.Marshal(body)
		if err != nil {
			if detailed {
				return value, Failure{Err: Invalid}
			}
			return value, Invalid
		}
	}
	if detailed {
		data, err = c.requestDetailed(ctx, method, path, token, data, policy)
	} else {
		data, err = c.request(ctx, method, path, token, data, policy)
	}
	if err != nil {
		return value, err
	}
	if serde.Parse(data, &value) != nil {
		if detailed {
			return value, Failure{Err: Unavailable}
		}
		return value, Unavailable
	}
	return value, nil
}

func accountPercentEncode(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		if text.IsASCIIURIUnreserved(c) {
			b.WriteByte(c)
		} else {
			const hex = "0123456789ABCDEF"
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}
