// Package webdav 实现云剪贴板 WebDAV 探测所需的最小协议。
package webdav

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/weburl"
	"msime/core/netx"
	"msime/core/prefs"
)

const (
	rootPath         = "msime-clipboard/"
	probePrefix      = rootPath + "probe-"
	requestTimeout   = 30 * time.Second
	maxSmallBytes    = 4096
	maxListing       = 2 << 20
	probeRacers      = 4
	maxRateRetry     = 3
	maxRateWait      = 8 * time.Second
	maxExchangeBody  = 2 << 20
	maxExchangeError = 4 << 10
	stateFile        = "cloud-clipboard-webdav-state"
	lockFile         = "cloud-clipboard-relay.lock"
)

// CodeError 是探测失败时交给 wire 层的稳定错误码。
type CodeError struct{ Code string }

func (e *CodeError) Error() string { return e.Code }

// DictionaryStore 提供词库同步主流程需要的 WebDAV 原语。
// 它复用探测使用的网络策略、鉴权和限流处理，不持有词库状态。
type DictionaryStore struct{ client *client }

// ExchangeResponse 是低层 relay exchange 的 HTTP 答复。
type ExchangeResponse struct {
	Status int    `json:"status"`
	Body   string `json:"body"`
}

// WithRelayLock 在云剪贴板 WebDAV 的共享锁内执行一次操作。
// 端到端驱动和直连动作共用这把锁，避免同时读写同一个本机密钥串或日志缓存。
func WithRelayLock(directory string, action func() error) error {
	if !pathtrust.IsAbs(directory) {
		return &CodeError{Code: "relay_storage"}
	}
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return &CodeError{Code: "relay_storage"}
	}
	file, err := storage.OpenPrivateLockFile(path.Join(directory, lockFile))
	if err != nil {
		return &CodeError{Code: "relay_storage"}
	}
	guard, err := filelock.Exclusive(file)
	if err != nil {
		return &CodeError{Code: "relay_storage"}
	}
	defer guard.Release()
	return action()
}

func NewDictionaryStore(network *netx.Service, rawURL, username, password string) (*DictionaryStore, error) {
	if !prefs.ValidRelayURL(rawURL) || !prefs.ValidWebDavUsername(username) || !prefs.ValidWebDavPassword(password) {
		return nil, &CodeError{Code: "relay_not_configured"}
	}
	if network == nil {
		return nil, &CodeError{Code: "relay_unavailable"}
	}
	client, err := newClient(network, rawURL, username, password)
	if err != nil {
		return nil, &CodeError{Code: "relay_unavailable"}
	}
	return &DictionaryStore{client: client}, nil
}

func (store *DictionaryStore) Close() error { return store.client.close() }

func (store *DictionaryStore) List(ctx context.Context, relative string) ([]string, error) {
	res, err := store.client.call(ctx, request{method: "PROPFIND", relativePath: relative, depth: "1", body: []byte(`<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/></d:prop></d:propfind>`), limit: maxListing})
	if err != nil {
		return nil, &CodeError{Code: errorCode(err)}
	}
	if res.status == http.StatusNotFound {
		return nil, nil
	}
	if res.status != http.StatusMultiStatus {
		return nil, &CodeError{Code: "webdav_unsupported"}
	}
	names, err := listingNames(res.body)
	if err != nil {
		return nil, &CodeError{Code: "webdav_unsupported"}
	}
	return names, nil
}

func (store *DictionaryStore) Get(ctx context.Context, relative string, limit int64) ([]byte, error) {
	res, err := store.client.call(ctx, request{method: http.MethodGet, relativePath: relative, limit: limit})
	if err != nil {
		return nil, &CodeError{Code: errorCode(err)}
	}
	if res.status == http.StatusNotFound {
		return nil, nil
	}
	if res.status != http.StatusOK {
		return nil, &CodeError{Code: "webdav_unsupported"}
	}
	return res.body, nil
}

func (store *DictionaryStore) Create(ctx context.Context, relative string, body []byte) (bool, error) {
	directory := path.Dir(relative)
	if directory == "." {
		directory = ""
	} else {
		directory += "/"
	}
	created, err := store.client.createIn(ctx, directory, relative, body)
	if err != nil {
		return false, &CodeError{Code: errorCode(err)}
	}
	return created, nil
}

func (store *DictionaryStore) Mkcol(ctx context.Context, relative string) error {
	_, err := store.client.mkcol(ctx, relative)
	if err != nil {
		return &CodeError{Code: errorCode(err)}
	}
	return nil
}

func (store *DictionaryStore) Delete(ctx context.Context, relative string) error {
	_, err := store.client.delete(ctx, relative)
	if err != nil {
		return &CodeError{Code: errorCode(err)}
	}
	return nil
}

// Exchange 只复用 WebDAV 的 URL、Basic 鉴权、超时、限流和响应上限，不执行端到端加密驱动。
func (store *DictionaryStore) Exchange(ctx context.Context, method, rawPath string, body *string) (ExchangeResponse, error) {
	return store.client.exchange(ctx, method, rawPath, body)
}

var (
	errUnavailable  = errors.New("relay_unavailable")
	errUnsupported  = errors.New("webdav_unsupported")
	errUnauthorized = errors.New("relay_unauthorized")
	errRateLimited  = errors.New("webdav_rate_limited")
)

type request struct {
	method       string
	relativePath string
	depth        string
	destination  string
	body         []byte
	limit        int64
}

type response struct {
	status     int
	retryAfter time.Duration
	body       []byte
}

type client struct {
	http  *netx.Client
	base  *url.URL
	user  string
	pass  string
	close func() error
}

// Probe 验证网盘支持云剪贴板日志所需的目录、读取、列举和独占 MOVE 语义。
// 成功后会删除 directory 中的旧探测状态，允许用户重新信任当前网盘内容。
func Probe(ctx context.Context, network *netx.Service, rawURL, username, password, directory string) error {
	if !prefs.ValidRelayURL(rawURL) || !prefs.ValidWebDavUsername(username) || !prefs.ValidWebDavPassword(password) {
		return &CodeError{Code: "relay_not_configured"}
	}
	if directory != "" && (len(directory) > 16*1024 || !pathtrust.IsAbs(directory)) {
		return &CodeError{Code: "invalid_cloud_clipboard"}
	}
	if network == nil {
		return &CodeError{Code: "relay_unavailable"}
	}
	c, err := newClient(network, rawURL, username, password)
	if err != nil {
		return &CodeError{Code: "relay_unavailable"}
	}
	defer c.close()
	if err := c.probe(ctx); err != nil {
		return &CodeError{Code: errorCode(err)}
	}
	if directory != "" {
		if err := trust(directory); err != nil {
			return &CodeError{Code: "relay_storage"}
		}
	}
	return nil
}

// ProbeDictionary 验证「我的词条」网盘密钥串所需的 WebDAV 目录语义。
// 它只测试 `msime-dictionary/keyring/`，不会触碰云剪贴板的目录，也不修改本机同步状态。
func ProbeDictionary(ctx context.Context, network *netx.Service, rawURL, username, password string) error {
	if !prefs.ValidRelayURL(rawURL) || !prefs.ValidWebDavUsername(username) || !prefs.ValidWebDavPassword(password) {
		return &CodeError{Code: "relay_not_configured"}
	}
	if network == nil {
		return &CodeError{Code: "relay_unavailable"}
	}
	c, err := newClient(network, rawURL, username, password)
	if err != nil {
		return &CodeError{Code: "relay_unavailable"}
	}
	defer c.close()
	if _, err := c.mkcol(ctx, "msime-dictionary/"); err != nil {
		return &CodeError{Code: errorCode(err)}
	}
	if err := c.probeAt(ctx, "msime-dictionary/keyring/"); err != nil {
		return &CodeError{Code: errorCode(err)}
	}
	return nil
}

func errorCode(err error) string {
	switch {
	case errors.Is(err, errUnauthorized):
		return "relay_unauthorized"
	case errors.Is(err, errRateLimited):
		return "webdav_rate_limited"
	case errors.Is(err, errUnsupported):
		return "webdav_unsupported"
	default:
		return "relay_unavailable"
	}
}

func newClient(network *netx.Service, rawURL, username, password string) (*client, error) {
	parsed, err := weburl.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	target, err := url.Parse(parsed.String())
	if err != nil || target.User != nil || target.RawQuery != "" || target.Fragment != "" {
		return nil, errors.New("invalid WebDAV URL")
	}
	endpoint := &url.URL{Scheme: target.Scheme, Host: target.Host}
	httpClient, err := network.Client(netx.Profile{
		Endpoint:      endpoint.String(),
		UserAgent:     "MSIME/" + runtime.GOOS,
		TotalTimeout:  requestTimeout,
		RedirectLimit: 0,
	})
	if err != nil {
		return nil, err
	}
	return &client{http: httpClient, base: target, user: username, pass: password, close: httpClient.Close}, nil
}

func (c *client) closeRequest(response *http.Response) { _ = response.Body.Close() }

func (c *client) url(relative string) (*url.URL, error) {
	if relative == "" || strings.HasPrefix(relative, "/") || strings.Contains(relative, "//") || strings.Contains(relative, "..") {
		return nil, errUnsupported
	}
	for _, character := range relative {
		if character >= 'a' && character <= 'z' || character >= '0' && character <= '9' || strings.ContainsRune("-._/", character) {
			continue
		}
		return nil, errUnsupported
	}
	joined := *c.base
	joined.Path = strings.TrimRight(c.base.Path, "/") + "/" + relative
	joined.RawPath = ""
	joined.RawQuery = ""
	joined.Fragment = ""
	return &joined, nil
}

func (c *client) call(ctx context.Context, in request) (response, error) {
	for attempt := 0; ; attempt++ {
		out, err := c.send(ctx, in)
		if err != nil {
			return response{}, err
		}
		switch out.status {
		case http.StatusUnauthorized:
			return response{}, errUnauthorized
		case http.StatusTooManyRequests, http.StatusServiceUnavailable:
			if attempt >= maxRateRetry || out.retryAfter > maxRateWait {
				return response{}, errRateLimited
			}
			wait := out.retryAfter
			if wait == 0 {
				wait = time.Duration(1<<attempt) * time.Second
			}
			select {
			case <-ctx.Done():
				return response{}, ctx.Err()
			case <-time.After(wait):
			}
		default:
			return out, nil
		}
	}
}

func (c *client) send(ctx context.Context, in request) (response, error) {
	target, err := c.url(in.relativePath)
	if err != nil {
		return response{}, err
	}
	var body io.Reader
	if in.body != nil {
		body = bytes.NewReader(in.body)
	}
	req, err := http.NewRequestWithContext(ctx, in.method, target.String(), body)
	if err != nil {
		return response{}, errUnavailable
	}
	req.SetBasicAuth(c.user, c.pass)
	if in.depth != "" {
		req.Header.Set("Depth", in.depth)
	}
	if in.destination != "" {
		destination, err := c.url(in.destination)
		if err != nil {
			return response{}, err
		}
		req.Header.Set("Destination", destination.String())
		req.Header.Set("Overwrite", "F")
	}
	if in.body != nil {
		contentType := "application/json"
		if in.method == "PROPFIND" {
			contentType = "application/xml; charset=utf-8"
		}
		req.Header.Set("Content-Type", contentType)
	}
	res, err := c.http.DoWithTimeout(req, requestTimeout)
	if err != nil {
		return response{}, errUnavailable
	}
	defer c.closeRequest(res)
	limit := in.limit
	if limit <= 0 {
		limit = maxSmallBytes
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		limit = maxSmallBytes
	}
	data, readErr := netx.ReadBounded(res, limit)
	if readErr != nil {
		return response{}, errUnavailable
	}
	return response{status: res.StatusCode, retryAfter: retryAfter(res.Header.Get("Retry-After")), body: data}, nil
}

func (c *client) exchange(ctx context.Context, method, rawPath string, body *string) (ExchangeResponse, error) {
	if method != http.MethodGet && method != http.MethodPut && method != http.MethodPost && method != http.MethodDelete {
		return ExchangeResponse{}, errUnsupported
	}
	if !validExchangePath(rawPath) {
		return ExchangeResponse{}, errUnsupported
	}
	for attempt := 0; ; attempt++ {
		response, err := c.exchangeOnce(ctx, method, rawPath, body)
		if err != nil {
			return ExchangeResponse{}, err
		}
		if response.Status == http.StatusUnauthorized {
			return ExchangeResponse{}, errUnauthorized
		}
		if response.Status != http.StatusTooManyRequests && response.Status != http.StatusServiceUnavailable || attempt >= maxRateRetry {
			return response, nil
		}
		select {
		case <-ctx.Done():
			return ExchangeResponse{}, ctx.Err()
		case <-time.After(time.Duration(1<<attempt) * time.Second):
		}
	}
}

func (c *client) exchangeOnce(ctx context.Context, method, rawPath string, body *string) (ExchangeResponse, error) {
	parsed, err := url.Parse(rawPath)
	if err != nil || parsed.Path == "" || !strings.HasPrefix(parsed.Path, "/") {
		return ExchangeResponse{}, errUnsupported
	}
	target := *c.base
	target.Path = strings.TrimRight(c.base.Path, "/") + parsed.Path
	target.RawPath = ""
	target.RawQuery = parsed.RawQuery
	target.Fragment = ""
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(*body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), reader)
	if err != nil {
		return ExchangeResponse{}, errUnavailable
	}
	req.SetBasicAuth(c.user, c.pass)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.DoWithTimeout(req, requestTimeout)
	if err != nil {
		return ExchangeResponse{}, errUnavailable
	}
	defer c.closeRequest(res)
	limit := int64(maxExchangeError)
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		limit = maxExchangeBody
	}
	data, err := netx.ReadBounded(res, limit)
	if err != nil || !utf8.Valid(data) {
		return ExchangeResponse{}, errUnavailable
	}
	return ExchangeResponse{Status: res.StatusCode, Body: string(data)}, nil
}

func validExchangePath(value string) bool {
	if value == "" || !strings.HasPrefix(value, "/v1/users/me/clipboard") || strings.Contains(value, "//") || strings.Contains(value, "..") {
		return false
	}
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || strings.ContainsRune("/_-?=", char) {
			continue
		}
		return false
	}
	return true
}

func retryAfter(value string) time.Duration {
	seconds, err := strconv.ParseUint(strings.TrimSpace(value), 10, 32)
	if err != nil {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

func (c *client) probe(ctx context.Context) error {
	return c.probeAt(ctx, rootPath)
}

func (c *client) probeAt(ctx context.Context, root string) error {
	root = strings.Trim(root, "/") + "/"
	if _, err := c.mkcol(ctx, root); err != nil {
		return err
	}
	suffix, err := randomHex(8)
	if err != nil {
		return errUnavailable
	}
	dir := root + probePrefix + suffix + "/"
	created, err := c.mkcol(ctx, dir)
	if err != nil {
		return err
	}
	if !created {
		return errUnsupported
	}
	defer func() { _, _ = c.delete(context.Background(), dir) }()
	if err := c.probeInside(ctx, dir); err != nil {
		return err
	}
	return nil
}

func (c *client) probeInside(ctx context.Context, dir string) error {
	target := dir + "once.json"
	created, err := c.createIn(ctx, dir, target, []byte("first"))
	if err != nil || !created {
		return firstError(err, errUnsupported)
	}
	created, err = c.createIn(ctx, dir, target, []byte("second"))
	if err != nil {
		return err
	}
	if created {
		return errUnsupported
	}
	data, err := c.get(ctx, target)
	if err != nil || !bytes.Equal(data, []byte("first")) {
		return firstError(err, errUnsupported)
	}
	names, err := c.list(ctx, dir)
	if err != nil {
		return err
	}
	if !contains(names, "once.json") {
		return errUnsupported
	}
	raceTarget := dir + "race.json"
	results := make(chan createResult, probeRacers)
	var wait sync.WaitGroup
	for index := 0; index < probeRacers; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			ok, err := c.createIn(ctx, dir, raceTarget, []byte(fmt.Sprintf("racer-%d", index)))
			results <- createResult{index: index, created: ok, err: err}
		}(index)
	}
	wait.Wait()
	close(results)
	winner := -1
	for result := range results {
		if result.err != nil {
			return result.err
		}
		if result.created {
			if winner != -1 {
				return errUnsupported
			}
			winner = result.index
		}
	}
	if winner == -1 {
		return errUnsupported
	}
	data, err = c.get(ctx, raceTarget)
	if err != nil || string(data) != fmt.Sprintf("racer-%d", winner) {
		return firstError(err, errUnsupported)
	}
	return nil
}

type createResult struct {
	index   int
	created bool
	err     error
}

func (c *client) mkcol(ctx context.Context, relative string) (bool, error) {
	res, err := c.call(ctx, request{method: "MKCOL", relativePath: relative, limit: maxSmallBytes})
	if err != nil {
		return false, err
	}
	switch res.status {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		return true, nil
	case http.StatusMethodNotAllowed:
		return false, nil
	default:
		return false, errUnsupported
	}
}

func (c *client) createIn(ctx context.Context, directory, target string, body []byte) (bool, error) {
	suffix, err := randomHex(16)
	if err != nil {
		return false, errUnavailable
	}
	temporary := directory + strconv.FormatInt(time.Now().Unix(), 10) + "-" + suffix + ".json"
	res, err := c.call(ctx, request{method: http.MethodPut, relativePath: temporary, body: body, limit: maxSmallBytes})
	if err != nil {
		return false, err
	}
	if res.status != http.StatusOK && res.status != http.StatusCreated && res.status != http.StatusNoContent {
		return false, errUnsupported
	}
	res, err = c.call(ctx, request{method: "MOVE", relativePath: temporary, destination: target, limit: maxSmallBytes})
	if err != nil {
		_, _ = c.delete(context.Background(), temporary)
		return false, err
	}
	switch res.status {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		return true, nil
	case http.StatusConflict, http.StatusPreconditionFailed:
		_, _ = c.delete(context.Background(), temporary)
		return false, nil
	default:
		_, _ = c.delete(context.Background(), temporary)
		return false, errUnsupported
	}
}

func (c *client) get(ctx context.Context, relative string) ([]byte, error) {
	res, err := c.call(ctx, request{method: http.MethodGet, relativePath: relative, limit: maxSmallBytes})
	if err != nil {
		return nil, err
	}
	switch res.status {
	case http.StatusOK:
		return res.body, nil
	case http.StatusNotFound:
		return nil, errUnsupported
	default:
		return nil, errUnsupported
	}
}

func (c *client) list(ctx context.Context, relative string) ([]string, error) {
	res, err := c.call(ctx, request{method: "PROPFIND", relativePath: relative, depth: "1", body: []byte(`<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/></d:prop></d:propfind>`), limit: maxListing})
	if err != nil {
		return nil, err
	}
	if res.status == http.StatusNotFound {
		return nil, errUnsupported
	}
	if res.status != http.StatusMultiStatus {
		return nil, errUnsupported
	}
	return listingNames(res.body)
}

func listingNames(data []byte) ([]string, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var names []string
	var collecting bool
	var value strings.Builder
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return names, nil
		}
		if err != nil {
			return nil, errUnsupported
		}
		switch element := token.(type) {
		case xml.StartElement:
			if element.Name.Local == "href" {
				collecting = true
				value.Reset()
			}
		case xml.CharData:
			if collecting {
				value.Write(element)
			}
		case xml.EndElement:
			if element.Name.Local == "href" && collecting {
				collecting = false
				name := value.String()
				if index := strings.IndexAny(name, "?#"); index >= 0 {
					name = name[:index]
				}
				name = strings.TrimRight(name, "/")
				if index := strings.LastIndexByte(name, '/'); index >= 0 {
					name = name[index+1:]
				}
				if name != "" {
					names = append(names, name)
				}
			}
		}
	}
}

func (c *client) delete(ctx context.Context, relative string) (bool, error) {
	res, err := c.call(ctx, request{method: http.MethodDelete, relativePath: relative, limit: maxSmallBytes})
	if err != nil {
		return false, err
	}
	switch res.status {
	case http.StatusOK, http.StatusAccepted, http.StatusNoContent, http.StatusNotFound:
		return true, nil
	default:
		return false, errUnsupported
	}
}

func randomHex(size int) (string, error) {
	bytes := make([]byte, size)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	const digits = "0123456789abcdef"
	encoded := make([]byte, size*2)
	for index, value := range bytes {
		encoded[index*2] = digits[value>>4]
		encoded[index*2+1] = digits[value&15]
	}
	return string(encoded), nil
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func firstError(got, fallback error) error {
	if got != nil {
		return got
	}
	return fallback
}

func trust(directory string) error {
	info, err := os.Stat(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.IsDir() {
		return errUnavailable
	}
	lock, err := storage.OpenPrivateLockFile(path.Join(directory, lockFile))
	if err != nil {
		return err
	}
	guard, err := filelock.Exclusive(lock)
	if err != nil {
		return err
	}
	defer guard.Release()
	err = os.Remove(path.Join(directory, stateFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
