package svc

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/clipboard/webdav"
	"msime/core/netx"
	"msime/core/prefs"
	"msime/core/router"
	"msime/core/wire"
)

const (
	relayCloudClipboardExchangeRequestLimit  = 131_072
	relayCloudClipboardExchangeBodyLimit     = 64 * 1024
	relayCloudClipboardExchangeErrorLimit    = 4 * 1024
	relayCloudClipboardExchangeResponseLimit = 2 * 1024 * 1024
	relayCloudClipboardExchangePath          = "/v1/users/me/clipboard"
)

type relayCloudClipboardExchangeRequest struct {
	_         sjson.DenyUnknownFields
	Backend   *string `json:"backend"`
	URL       string  `json:"url"`
	Token     *string `json:"token"`
	Username  *string `json:"username"`
	Password  *string `json:"password"`
	Directory *string `json:"directory"`
	Method    string  `json:"method"`
	Path      string  `json:"path"`
	Body      *string `json:"body"`
}

func init() { addArea("relay_cloud_clipboard_exchange", relayCloudClipboardExchangeRegister) }

func relayCloudClipboardExchangeRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "relay_cloud_clipboard_exchange",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return relayCloudClipboardExchange(r, d) })
}

func relayCloudClipboardExchange(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > relayCloudClipboardExchangeRequestLimit {
		return Err("invalid_cloud_clipboard", nil)
	}
	var request relayCloudClipboardExchangeRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("invalid_cloud_clipboard", nil)
	}
	backend := "relay"
	if request.Backend != nil {
		backend = *request.Backend
	}
	if !relayCloudClipboardExchangeRequestValid(request, backend) {
		return Err("invalid_cloud_clipboard", nil)
	}
	if backend == "webdav" {
		if !prefs.ValidRelayURL(request.URL) || !prefs.ValidWebDavUsername(*request.Username) || !prefs.ValidWebDavPassword(*request.Password) {
			return Err("relay_not_configured", nil)
		}
		if d.Network == nil {
			return Err("relay_unavailable", nil)
		}
		store, err := webdav.NewDictionaryStore(d.Network, request.URL, *request.Username, *request.Password)
		if err != nil {
			return Err(webdavExchangeErrorCode(err), nil)
		}
		defer store.Close()
		response, err := store.Exchange(r.Ctx, request.Method, request.Path, request.Body)
		if err != nil {
			return Err(webdavExchangeErrorCode(err), nil)
		}
		return OK(response)
	}
	if !prefs.ValidRelayURL(request.URL) || request.Token == nil || !prefs.ValidRelayToken(*request.Token) {
		return Err("relay_not_configured", nil)
	}
	if d.Network == nil {
		return Err("relay_unavailable", nil)
	}
	response, err := sendRelayCloudClipboardExchange(r.Ctx, d.Network, request.URL, *request.Token, request.Method, request.Path, request.Body)
	if err != nil {
		if errors.Is(err, errRelayCloudClipboardUnauthorized) {
			return Err("relay_unauthorized", nil)
		}
		return Err("relay_unavailable", nil)
	}
	return OK(response)
}

func webdavExchangeErrorCode(err error) string {
	if code, ok := err.(*webdav.CodeError); ok {
		return code.Code
	}
	switch err.Error() {
	case "relay_unauthorized":
		return "relay_unauthorized"
	case "webdav_unsupported":
		return "webdav_unsupported"
	default:
		return "relay_unavailable"
	}
}

func relayCloudClipboardExchangeRequestValid(request relayCloudClipboardExchangeRequest, backend string) bool {
	switch backend {
	case "relay":
		if request.Token == nil || request.Username != nil || request.Password != nil || request.Directory != nil {
			return false
		}
	case "webdav":
		if request.Token != nil || request.Username == nil || request.Password == nil || request.Directory == nil || !pathtrust.IsAbs(*request.Directory) || len(*request.Directory) > 16*1024 {
			return false
		}
	default:
		return false
	}
	if request.Method != http.MethodGet && request.Method != http.MethodPut && request.Method != http.MethodPost && request.Method != http.MethodDelete {
		return false
	}
	if !validRelayCloudClipboardPath(request.Path) || (request.Body != nil && len(*request.Body) > relayCloudClipboardExchangeBodyLimit) {
		return false
	}
	return request.URL != ""
}

func validRelayCloudClipboardPath(path string) bool {
	if path != relayCloudClipboardExchangePath && !strings.HasPrefix(path, relayCloudClipboardExchangePath+"/") {
		return false
	}
	if strings.Contains(path, "//") {
		return false
	}
	for _, b := range []byte(path) {
		if b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.ContainsRune("/_-?=", rune(b)) {
			continue
		}
		return false
	}
	return true
}

func sendRelayCloudClipboardExchange(ctx context.Context, network *netx.Service, rawURL, token, method, path string, body *string) (account.ClipboardHTTPResponse, error) {
	var zero account.ClipboardHTTPResponse
	base, err := url.Parse(rawURL)
	if err != nil {
		return zero, err
	}
	if base.User != nil || base.RawQuery != "" || base.Fragment != "" || base.Opaque != "" {
		return zero, errors.New("invalid relay URL")
	}
	target, err := url.Parse(strings.TrimRight(rawURL, "/") + path)
	if err != nil {
		return zero, err
	}
	if target.Scheme != base.Scheme || target.Host != base.Host || target.User != nil || target.Fragment != "" {
		return zero, errors.New("invalid relay target")
	}
	client, err := network.Client(netx.Profile{
		Endpoint:        rawURL,
		UserAgent:       "MSIME/" + runtime.GOOS,
		TotalTimeout:    30 * time.Second,
		ReadIdleTimeout: 30 * time.Second,
		RedirectLimit:   0,
		HTTPSOnly:       base.Scheme == "https",
	})
	if err != nil {
		return zero, err
	}
	defer client.Close()
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(*body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), reader)
	if err != nil {
		return zero, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return zero, err
	}
	if res.StatusCode == http.StatusUnauthorized {
		_ = res.Body.Close()
		return zero, errRelayCloudClipboardUnauthorized
	}
	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		data, readErr := netx.ReadBounded(res, relayCloudClipboardExchangeErrorLimit)
		if readErr != nil || !utf8.Valid(data) {
			data = nil
		}
		return account.ClipboardHTTPResponse{Status: uint16(res.StatusCode), Body: string(data)}, nil
	}
	if res.ContentLength > relayCloudClipboardExchangeResponseLimit {
		_ = res.Body.Close()
		return zero, errRelayCloudClipboardResponseUnavailable
	}
	data, err := netx.ReadBounded(res, relayCloudClipboardExchangeResponseLimit)
	if err != nil || !utf8.Valid(data) {
		return zero, errRelayCloudClipboardResponseUnavailable
	}
	return account.ClipboardHTTPResponse{Status: uint16(res.StatusCode), Body: string(data)}, nil
}

var (
	errRelayCloudClipboardUnauthorized        = errors.New("relay unauthorized")
	errRelayCloudClipboardResponseUnavailable = errors.New("relay response unavailable")
)

func relayCloudClipboardExchangeRust(r *Request, rust router.Caller) []byte {
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := rust.Call(r.Ctx, r.Method, r.Params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return answer
}
