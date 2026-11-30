package account

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"msime/core/base/serde"
	"msime/core/netx"
)

// ClipboardHTTPRequest 只承载 Rust 驱动的传输指令，不解释密文或设备协议。
type ClipboardHTTPRequest struct {
	_      serde.Serde `serde:"HttpRequest"`
	Method string      `json:"method" serde:"method"`
	Path   string      `json:"path" serde:"path"`
	Body   *string     `json:"body" serde:"body"`
}

type ClipboardHTTPResponse struct {
	_      serde.Serde `serde:"HttpResponse"`
	Status uint16      `json:"status" serde:"status"`
	Body   string      `json:"body" serde:"body,default"`
}

func (c *BackendClient) ClipboardE2E(ctx context.Context, descriptor ClipboardHTTPRequest, token string) (ClipboardHTTPResponse, error) {
	var zero ClipboardHTTPResponse
	switch descriptor.Method {
	case http.MethodGet, http.MethodPut, http.MethodPost, http.MethodDelete:
	default:
		return zero, Invalid
	}
	if descriptor.Path != clipboardPath && !strings.HasPrefix(descriptor.Path, clipboardPath+"/") || strings.Contains(descriptor.Path, "..") {
		return zero, Invalid
	}
	var body []byte
	if descriptor.Body != nil {
		body = []byte(*descriptor.Body)
	}
	policy := jsonPolicy()
	request, err := c.prepare(ctx, descriptor.Method, descriptor.Path, &token, body, policy)
	if err != nil {
		return zero, err
	}
	response, err := c.send(request, policy.timeout)
	if err != nil {
		return zero, Unavailable
	}
	result := ClipboardHTTPResponse{Status: uint16(response.StatusCode)}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		data, err := netx.ReadBounded(response, maxErrorBytes)
		if err == nil && utf8.Valid(data) {
			result.Body = string(data)
		}
		return result, nil
	}
	const limit = 2 * 1024 * 1024
	if response.ContentLength > limit {
		_ = response.Body.Close()
		return zero, Unavailable
	}
	data, err := netx.ReadBounded(response, limit)
	if err != nil || !utf8.Valid(data) {
		return zero, Unavailable
	}
	result.Body = string(data)
	return result, nil
}
