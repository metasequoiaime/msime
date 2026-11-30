package netx

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http/httpguts"
	"msime/core/prefs"
)

var (
	ErrClosed        = errors.New("network service closed")
	ErrRequiredProxy = errors.New("required proxy unavailable")
	ErrReadIdle      = errors.New("network read idle timeout")
	ErrBodyLimit     = errors.New("network response body limit exceeded")
)

// Options 明确注入网络边界；空值使用系统代理快照、真实拨号和固定 Mozilla 根。构造时复制根池，调用方不能在请求期间修改它。
type Options struct {
	RootCAs     *x509.CertPool
	DialContext func(context.Context, string, string) (net.Conn, error)
	LookupEnv   func(string) (string, bool)
	SystemProxy func() (httpProxy, httpsProxy, noProxy string)
}

func NewService(options Options) *Service {
	if options.RootCAs != nil {
		options.RootCAs = options.RootCAs.Clone()
	}
	return &Service{options: options}
}

// Profile 由业务调用方按原客户端选择。Endpoint 非空时按该固定源站预先选代理策略，业务层负责固定源站的 URL 约束。RedirectLimit 为零时不跟随；TotalTimeout 为零时不设总时限，ReadIdleTimeout 只限制等待响应头和每次正文读取，不截断持续下载。
type Profile struct {
	Endpoint        string
	UserAgent       string
	TotalTimeout    time.Duration
	ConnectTimeout  time.Duration
	ReadIdleTimeout time.Duration
	RedirectLimit   int
	HTTPSOnly       bool
}

type clientPool struct {
	policy    prefs.NetworkPreferences
	http      *http.Client
	transport *http.Transport
	users     int
}

// Client 的连接池只在下一次请求观察到不同的原始偏好时替换；已领取的旧池活到响应正文关闭。
type Client struct {
	service  *Service
	profile  Profile
	lifetime context.Context
	cancel   context.CancelCauseFunc
	mu       sync.Mutex
	closed   bool
	current  *clientPool
	pools    map[*clientPool]struct{}
}

func (s *Service) Client(profile Profile) (*Client, error) {
	if profile.TotalTimeout < 0 || profile.ConnectTimeout < 0 || profile.ReadIdleTimeout < 0 || profile.RedirectLimit < 0 || !httpguts.ValidHeaderFieldValue(profile.UserAgent) {
		return nil, errors.New("invalid network client profile")
	}
	if profile.Endpoint != "" {
		endpoint, err := url.Parse(profile.Endpoint)
		if err != nil || !validTarget(endpoint) {
			return nil, errors.New("invalid network client endpoint")
		}
	}
	lifetime, cancel := context.WithCancelCause(context.Background())
	client := &Client{service: s, profile: profile, lifetime: lifetime, cancel: cancel, pools: make(map[*clientPool]struct{})}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		cancel(ErrClosed)
		return nil, ErrClosed
	}
	if s.clients == nil {
		s.clients = make(map[*Client]struct{})
	}
	s.clients[client] = struct{}{}
	s.mu.Unlock()
	// 与旧账号客户端一样，构造时就验证 required 策略并捕获系统配置；Install 不承担这些工作。
	pool, err := client.acquire()
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	client.release(pool)
	return client, nil
}

func (c *Client) acquire() (*clientPool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, ErrClosed
	}
	policy := c.service.Snapshot().Network
	if c.current == nil || c.current.policy != policy {
		pool, err := c.buildPool(policy)
		if err != nil {
			return nil, err
		}
		old := c.current
		c.current = pool
		c.pools[pool] = struct{}{}
		if old != nil {
			old.transport.CloseIdleConnections()
			if old.users == 0 {
				delete(c.pools, old)
			}
		}
	}
	c.current.users++
	return c.current, nil
}

func (c *Client) release(pool *clientPool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	pool.users--
	if c.closed || pool != c.current {
		// 也关闭替换之前刚领取、替换之后才真正发出的请求所留下的空闲连接。
		pool.transport.CloseIdleConnections()
		if pool.users == 0 {
			delete(c.pools, pool)
		}
	}
}

func (c *Client) Close() error {
	c.mu.Lock()
	c.closed = true
	c.cancel(ErrClosed)
	for pool := range c.pools {
		pool.transport.CloseIdleConnections()
	}
	// 关闭后不再领取池；尚未读完的正文只保留自己的租约，不能让关闭的客户端继续持有所有退休池。
	c.pools = nil
	c.current = nil
	c.mu.Unlock()
	c.service.mu.Lock()
	delete(c.service.clients, c)
	c.service.mu.Unlock()
	return nil
}

func validTarget(target *url.URL) bool {
	if target == nil || (target.Scheme != "https" && target.Scheme != "http") || target.Host == "" {
		return false
	}
	// WHATWG 库保留的原始路径通过 net/url 的公开 Opaque 表示；只接受同一 Host 的层级目标，发送仍由标准 Transport 负责。
	return target.Opaque == "" || target.Path == "" && target.RawPath == "" && target.RawQuery == "" && !target.ForceQuery && strings.HasPrefix(target.Opaque, "//"+target.Host+"/")
}

func proxyEligible(target *url.URL, mode prefs.ProxyMode) bool {
	host := target.Hostname()
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return target.Scheme == "https" && mode != prefs.ProxyModeNone && !prefs.IsLocalHost(host)
}

func (c *Client) proxy(policy prefs.NetworkPreferences) (func(*http.Request) (*url.URL, error), func(context.Context, *url.URL, string) (http.Header, error), error) {
	mode := policy.EffectiveMode()
	if c.profile.Endpoint != "" {
		endpoint, _ := url.Parse(c.profile.Endpoint)
		if !proxyEligible(endpoint, mode) {
			return nil, nil, nil
		}
	}
	if mode == prefs.ProxyModeNone {
		return nil, nil, nil
	}
	var selectProxy func(*url.URL) *proxyIntercept
	if mode == prefs.ProxyModeCustom || mode == prefs.ProxyModeCustomRequired {
		normalized, ok := prefs.NormalizedProxyURL(policy.ProxyServer)
		if !ok {
			return nil, nil, ErrRequiredProxy
		}
		custom := parseSystemProxy(normalized)
		selectProxy = func(target *url.URL) *proxyIntercept {
			if proxyEligible(target, mode) {
				return custom
			}
			return nil
		}
	} else {
		lookup := c.service.options.LookupEnv
		if lookup == nil {
			lookup = os.LookupEnv
		}
		readSystem := readOSProxySettings
		if read := c.service.options.SystemProxy; read != nil {
			readSystem = func() systemProxySettings {
				httpProxy, httpsProxy, noProxy := read()
				return systemProxySettings{http: httpProxy, https: httpsProxy, noProxy: noProxy}
			}
		}
		matcher := captureSystemProxy(lookup, readSystem).matcher()
		selectProxy = matcher.intercept
	}
	proxy := func(request *http.Request) (*url.URL, error) {
		selected := selectProxy(request.URL)
		if selected == nil {
			return nil, nil
		}
		// 原构建没有 reqwest socks 特性；不能因 Go Transport 支持 SOCKS 就静默扩展协议。
		if selected.url.Scheme != "http" && selected.url.Scheme != "https" {
			return nil, errors.New("unsupported proxy scheme")
		}
		return selected.url, nil
	}
	connectHeaders := func(_ context.Context, _ *url.URL, target string) (http.Header, error) {
		selected := selectProxy(&url.URL{Scheme: "https", Host: target})
		headers := make(http.Header)
		if selected != nil && selected.authorization != "" {
			headers.Set("Proxy-Authorization", selected.authorization)
		}
		if c.profile.UserAgent != "" {
			headers.Set("User-Agent", c.profile.UserAgent)
		}
		return headers, nil
	}
	// 明文的系统代理也需要 Basic 头；User 只交给标准 Transport，绝不成为源站 Authorization。
	return func(request *http.Request) (*url.URL, error) {
		selected, err := proxy(request)
		if err != nil || selected == nil || request.URL.Scheme == "https" {
			return selected, err
		}
		intercept := selectProxy(request.URL)
		if intercept.authorization == "" {
			return selected, nil
		}
		copy := *selected
		// 不重复解码认证；该字段由 matcher 使用标准 BasicAuth 生成。
		auth := &http.Request{Header: http.Header{"Authorization": {intercept.authorization}}}
		user, password, _ := auth.BasicAuth()
		copy.User = url.UserPassword(user, password)
		return &copy, nil
	}, connectHeaders, nil
}

func (c *Client) buildPool(policy prefs.NetworkPreferences) (*clientPool, error) {
	proxy, connectHeaders, err := c.proxy(policy)
	if err != nil {
		return nil, err
	}
	roots := c.service.options.RootCAs
	if roots == nil {
		roots, err = defaultRootPool()
		if err != nil {
			return nil, err
		}
	}
	dial := c.service.options.DialContext
	if dial == nil {
		dialer := &net.Dialer{Timeout: c.profile.ConnectTimeout, KeepAliveConfig: net.KeepAliveConfig{Enable: true, Idle: 15 * time.Second, Interval: 15 * time.Second, Count: 3}}
		configureTCP(dialer)
		dial = dialer.DialContext
	}
	if c.profile.ConnectTimeout > 0 {
		underlying := dial
		dial = func(ctx context.Context, network, address string) (net.Conn, error) {
			ctx, cancel := context.WithTimeout(ctx, c.profile.ConnectTimeout)
			defer cancel()
			connection, err := underlying(ctx, network, address)
			if err != nil {
				return nil, err
			}
			deadline, _ := ctx.Deadline()
			if err := connection.SetDeadline(deadline); err != nil {
				_ = connection.Close()
				return nil, err
			}
			return connection, nil
		}
	}
	transport := &http.Transport{
		Proxy: proxy, GetProxyConnectHeader: connectHeaders, DialContext: dial,
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}, VerifyConnection: func(state tls.ConnectionState) error {
			// 标准链、有效期与主机名校验照常执行；补齐原 webpki 对 CA 证书充当服务器叶子的拒绝。
			if state.PeerCertificates[0].IsCA {
				return errors.New("TLS server leaf is a certificate authority")
			}
			return nil
		}},
		TLSNextProto:       make(map[string]func(string, *tls.Conn) http.RoundTripper),
		DisableCompression: true, IdleConnTimeout: 90 * time.Second, MaxIdleConnsPerHost: math.MaxInt,
	}
	client := &http.Client{Transport: redirectTransport{transport}, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if redirected, ok := next.Response.Body.(*stoppedRedirectBody); ok {
			next.Response.Header["Location"] = redirected.location
			if redirected.target != nil {
				target := *redirected.target
				next.URL = &target
			}
		}
		if c.profile.RedirectLimit == 0 {
			return http.ErrUseLastResponse
		}
		if len(via) > c.profile.RedirectLimit {
			return errors.New("network redirect limit exceeded")
		}
		if c.profile.HTTPSOnly && next.URL.Scheme != "https" {
			return errors.New("network redirect requires HTTPS")
		}
		// 原 tower redirect 不把新 Location 中的 userinfo 合成为源站认证；初次请求的 URL 认证仍由标准 Client 处理。
		next.URL.User = nil
		// reqwest 按相邻跳的 host 和有效端口删除敏感头；发生过跨源后，即使又跳回初始源，也不能从初始请求重新拷回认证。
		previous := next.URL
		for i := len(via) - 1; i >= 0; i-- {
			if previous.Hostname() != via[i].URL.Hostname() || effectivePort(previous) != effectivePort(via[i].URL) {
				for _, name := range []string{"Authorization", "Cookie", "Cookie2", "Proxy-Authorization", "Www-Authenticate"} {
					next.Header.Del(name)
				}
				break
			}
			previous = via[i].URL
		}
		prior := via[len(via)-1]
		if !(prior.URL.Scheme == "https" && next.URL.Scheme == "http") {
			referer := *prior.URL
			referer.User = nil
			referer.Fragment, referer.RawFragment = "", ""
			next.Header.Set("Referer", referer.String())
		} else if values, exists := prior.Header["Referer"]; exists {
			next.Header["Referer"] = append([]string(nil), values...)
		} else {
			next.Header.Del("Referer")
		}
		return nil
	}}
	return &clientPool{policy: policy, http: client, transport: transport}, nil
}

func effectivePort(target *url.URL) string {
	if port := target.Port(); port != "" {
		return port
	}
	if target.Scheme == "https" {
		return "443"
	}
	return "80"
}

func (c *Client) Do(request *http.Request) (*http.Response, error) {
	return c.DoWithTimeout(request, c.profile.TotalTimeout)
}

// DoWithTimeout 对应旧 RequestBuilder 的单次 timeout 覆盖；零表示本次不设总时限。调用方拥有响应正文，必须 Close。
func (c *Client) DoWithTimeout(request *http.Request, timeout time.Duration) (*http.Response, error) {
	if request == nil || !validTarget(request.URL) || timeout < 0 || (c.profile.HTTPSOnly && request.URL.Scheme != "https") {
		if request != nil && request.Body != nil {
			_ = request.Body.Close()
		}
		return nil, errors.New("invalid network request")
	}
	pool, err := c.acquire()
	if err != nil {
		if request.Body != nil {
			_ = request.Body.Close()
		}
		return nil, err
	}
	ctx, cancel := context.WithCancelCause(request.Context())
	stop := context.AfterFunc(c.lifetime, func() { cancel(ErrClosed) })
	var stopTimeout context.CancelFunc = func() {}
	if timeout > 0 {
		ctx, stopTimeout = context.WithTimeout(ctx, timeout)
	}
	var once sync.Once
	finish := func() { once.Do(func() { stop(); stopTimeout(); cancel(context.Canceled); c.release(pool) }) }
	copy := request.Clone(ctx)
	if copy.Header == nil {
		copy.Header = make(http.Header)
	}
	if c.profile.ConnectTimeout > 0 {
		copy = copy.WithContext(httptrace.WithClientTrace(copy.Context(), &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
			// TLS 与 CONNECT 都完成才撤销建连 deadline，不能只给 TCP 拨号单独计时。
			_ = info.Conn.SetDeadline(time.Time{})
		}}))
	}
	if _, exists := copy.Header["Accept"]; !exists {
		copy.Header.Set("Accept", "*/*")
	}
	if _, exists := copy.Header["User-Agent"]; !exists {
		copy.Header["User-Agent"] = []string{c.profile.UserAgent}
	}
	if copy.Body == http.NoBody && copy.ContentLength == 0 && len(copy.TransferEncoding) == 0 && (copy.Method == http.MethodGet || copy.Method == http.MethodHead) {
		// Header.WriteSubset 按原样键排除自动头。仅为 SDK 已明确标识的空 GET/HEAD 保留固定小写长度头，正文与 HTTP framing 仍完全交给标准 Transport。
		copy.Header["content-length"] = []string{"0"}
	}
	stopRead := startReadTimer(c.profile.ReadIdleTimeout, cancel)
	response, err := pool.http.Do(copy)
	stopRead()
	if err != nil {
		cause := context.Cause(ctx)
		finish()
		if cause != nil {
			return nil, cause
		}
		return nil, err
	}
	if stopped, ok := response.Body.(*stoppedRedirectBody); ok {
		response.Header["Location"] = stopped.location
		response.Body = stopped.ReadCloser
	}
	response.Body = &responseBody{ReadCloser: response.Body, ctx: ctx, cancel: cancel, idle: c.profile.ReadIdleTimeout, finish: finish}
	return response, nil
}

// ReadBounded 消费并关闭整个响应；上限外只多读一个字节，不能先分配服务端声明的 Content-Length。
func ReadBounded(response *http.Response, limit int64) ([]byte, error) {
	defer response.Body.Close()
	if limit < 0 || limit == math.MaxInt64 {
		return nil, errors.New("invalid network body limit")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, ErrBodyLimit
	}
	return body, nil
}

type responseBody struct {
	io.ReadCloser
	ctx      context.Context
	cancel   context.CancelCauseFunc
	idle     time.Duration
	finish   func()
	terminal error
}

func (body *responseBody) Read(buffer []byte) (int, error) {
	if body.terminal != nil {
		return 0, body.terminal
	}
	if cause := context.Cause(body.ctx); cause != nil {
		body.terminal = cause
		body.finish()
		return 0, cause
	}
	stopRead := func() {}
	if len(buffer) > 0 {
		stopRead = startReadTimer(body.idle, body.cancel)
	}
	n, err := body.ReadCloser.Read(buffer)
	stopRead()
	if err != nil {
		if cause := context.Cause(body.ctx); cause != nil {
			err = cause
		}
		body.terminal = err
		body.finish()
	}
	return n, err
}

func startReadTimer(idle time.Duration, cancel context.CancelCauseFunc) func() {
	if idle == 0 {
		return func() {}
	}
	var mu sync.Mutex
	reading := true
	timer := time.AfterFunc(idle, func() {
		mu.Lock()
		defer mu.Unlock()
		if reading {
			cancel(ErrReadIdle)
		}
	})
	return func() { mu.Lock(); reading = false; timer.Stop(); mu.Unlock() }
}

func (body *responseBody) Close() error {
	err := body.ReadCloser.Close()
	body.finish()
	return err
}
