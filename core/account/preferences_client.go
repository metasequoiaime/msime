package account

import (
	"context"
	"net/http"

	"msime/core/base/text"
)

func (c *BackendClient) PreferenceSchema(ctx context.Context, token string) (PreferenceSchema, error) {
	return c.preferenceSchema(ctx, token, false)
}

func (c *BackendClient) PreferenceSchemaDetailed(ctx context.Context, token string) (PreferenceSchema, error) {
	return c.preferenceSchema(ctx, token, true)
}

func (c *BackendClient) preferenceSchema(ctx context.Context, token string, detailed bool) (PreferenceSchema, error) {
	if !text.IsLowerHex(token, 64) {
		return PreferenceSchema{}, accountFailure(Invalid, detailed)
	}
	value, err := requestJSON[PreferenceSchema](ctx, c, http.MethodGet, "/v1/users/me/preferences/schema", &token, nil, jsonPolicy(), detailed)
	if err == nil {
		err = accountFailure(ValidatePreferenceSchema(value), detailed)
	}
	return value, err
}

func (c *BackendClient) Preferences(ctx context.Context, token string) (Preferences, error) {
	return c.preferences(ctx, token, nil, false)
}

func (c *BackendClient) PreferencesDetailed(ctx context.Context, token string) (Preferences, error) {
	return c.preferences(ctx, token, nil, true)
}

func (c *BackendClient) PutPreferences(ctx context.Context, value Preferences, token string) (Preferences, error) {
	return c.preferences(ctx, token, &value, false)
}

func (c *BackendClient) PutPreferencesDetailed(ctx context.Context, value Preferences, token string) (Preferences, error) {
	return c.preferences(ctx, token, &value, true)
}

func (c *BackendClient) preferences(ctx context.Context, token string, replacement *Preferences, detailed bool) (Preferences, error) {
	if !text.IsLowerHex(token, 64) {
		return Preferences{}, accountFailure(Invalid, detailed)
	}
	method := http.MethodGet
	var body any
	if replacement != nil {
		if err := ValidatePreferences(*replacement); err != nil {
			return Preferences{}, accountFailure(err, detailed)
		}
		method, body = http.MethodPut, *replacement
	}
	value, err := requestJSON[Preferences](ctx, c, method, "/v1/users/me/preferences", &token, body, jsonPolicy(), detailed)
	if err == nil {
		err = accountFailure(ValidatePreferences(value), detailed)
	}
	return value, err
}
