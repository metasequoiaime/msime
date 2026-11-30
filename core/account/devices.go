package account

import (
	"context"
	"net/http"

	"msime/core/base/serde"
	"msime/core/base/text"
)

type Device struct {
	ID         string `json:"id"`
	Platform   string `json:"platform"`
	Name       string `json:"name"`
	AppVersion string `json:"app_version"`
	CreatedAt  string `json:"created_at"`
	LastActive string `json:"last_active"`
	Current    bool   `json:"current"`
}

type Devices struct {
	Sessions []Device `json:"sessions"`
}

func ValidDeviceSessionID(id string) bool { return text.IsLowerHex(id, 64) }

func parseDevice(row any) (Device, bool) {
	object, ok := row.(map[string]any)
	if !ok {
		return Device{}, false
	}
	stringField := func(key string, maximum int) (string, bool) {
		value, ok := object[key].(string)
		return value, ok && text.IsBoundedText(value, maximum)
	}
	id, ok := stringField("id", 64)
	if !ok || !ValidDeviceSessionID(id) {
		return Device{}, false
	}
	platform, ok := stringField("platform", 32)
	if !ok {
		return Device{}, false
	}
	name, ok := stringField("name", 512)
	if !ok {
		return Device{}, false
	}
	version, ok := stringField("app_version", 64)
	if !ok {
		return Device{}, false
	}
	created, ok := object["created_at"].(string)
	if !ok || !validAccountTimestamp(created) {
		return Device{}, false
	}
	active, ok := object["last_active"].(string)
	if !ok || !validAccountTimestamp(active) {
		return Device{}, false
	}
	current, ok := object["current"].(bool)
	if !ok {
		return Device{}, false
	}
	return Device{ID: id, Platform: platform, Name: name, AppVersion: version, CreatedAt: created, LastActive: active, Current: current}, true
}

func parseDevices(data []byte) (Devices, error) {
	value, err := serde.ParseValue(data)
	if err != nil {
		return Devices{}, Failure{Err: Unavailable}
	}
	object, ok := value.(map[string]any)
	if !ok {
		return Devices{}, Failure{Err: Unavailable}
	}
	rows, ok := object["sessions"].([]any)
	if !ok {
		return Devices{}, Failure{Err: Unavailable}
	}
	sessions := make([]Device, 0, min(len(rows), 50))
	for _, row := range rows[:min(len(rows), 50)] {
		if device, valid := parseDevice(row); valid {
			sessions = append(sessions, device)
		}
	}
	return Devices{Sessions: sessions}, nil
}

func (c *BackendClient) Devices(ctx context.Context, token string) (Devices, error) {
	if !text.IsLowerHex(token, 64) {
		return Devices{}, Failure{Err: Invalid}
	}
	body, err := c.requestDetailed(ctx, http.MethodGet, "/v1/users/me/sessions", &token, nil, jsonPolicy())
	if err != nil {
		return Devices{}, err
	}
	return parseDevices(body)
}

func (c *BackendClient) RevokeDevice(ctx context.Context, id, token string) error {
	if !ValidDeviceSessionID(id) || !text.IsLowerHex(token, 64) {
		return Failure{Err: Invalid}
	}
	_, err := c.requestDetailed(ctx, http.MethodDelete, "/v1/users/me/sessions/"+id, &token, nil, jsonPolicy())
	return err
}

func (s *Session) Devices(ctx context.Context) (Devices, error) {
	_, value, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (Devices, error) {
		return api.Devices(ctx, token)
	})
	return value, err
}

func (s *Session) RevokeDevice(ctx context.Context, id string) (bool, error) {
	if !ValidDeviceSessionID(id) {
		return false, Invalid
	}
	devices, err := s.Devices(ctx)
	if err == nil {
		for _, device := range devices.Sessions {
			if device.ID == id && device.Current {
				if err := s.Logout(ctx, false); err != nil {
					return false, err
				}
				return true, nil
			}
		}
	}
	_, _, _, err = authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.RevokeDevice(ctx, id, token)
	})
	return false, err
}
