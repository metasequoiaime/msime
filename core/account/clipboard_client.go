package account

import (
	"context"
	"net/http"

	"msime/core/base/text"
)

const clipboardPath = "/v1/users/me/clipboard"

func (c *BackendClient) SetClipboardEnabled(ctx context.Context, enabled bool, token string) error {
	body := struct {
		Enabled bool `json:"enabled"`
	}{enabled}
	return c.empty(ctx, http.MethodPut, clipboardPath+"/settings", &token, body)
}

func (c *BackendClient) DeleteClipboard(ctx context.Context, id *string, token string) error {
	path := clipboardPath
	if id != nil {
		if !text.IsLowerHex(*id, 64) {
			return Invalid
		}
		path += "/" + *id
	}
	return c.empty(ctx, http.MethodDelete, path, &token, nil)
}

func (c *BackendClient) PinClipboard(ctx context.Context, id string, pinned bool, token string) error {
	if !text.IsLowerHex(id, 64) {
		return Invalid
	}
	body := struct {
		Pinned bool `json:"pinned"`
	}{pinned}
	return c.empty(ctx, http.MethodPut, clipboardPath+"/"+id+"/pin", &token, body)
}

func (c *BackendClient) SetClipboardRetention(ctx context.Context, days uint32, token string) error {
	switch days {
	case 0, 1, 7, 30:
	default:
		return Invalid
	}
	body := struct {
		Days uint32 `json:"days"`
	}{days}
	return c.empty(ctx, http.MethodPut, clipboardPath+"/retention", &token, body)
}
