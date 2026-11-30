package account

import (
	"context"
	"net/http"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
)

func (c *BackendClient) Providers(ctx context.Context) (map[string]bool, error) {
	type response struct {
		_         serde.Serde     `serde:"Providers"`
		Providers map[string]bool `serde:"providers"`
	}
	value, err := requestJSON[response](ctx, c, http.MethodGet, "/v1/auth/providers", nil, nil, jsonPolicy(), false)
	if err != nil {
		return nil, err
	}
	return value.Providers, validateProviders(value.Providers)
}

type challengeBody struct {
	Provider string `json:"provider"`
	Target   string `json:"target"`
	Purpose  string `json:"purpose"`
}

func (c *BackendClient) Challenge(ctx context.Context, provider, target string) (Challenge, error) {
	return c.challenge(ctx, provider, target, nil, "login", false)
}

func (c *BackendClient) ChallengeDetailed(ctx context.Context, provider, target string) (Challenge, error) {
	return c.challenge(ctx, provider, target, nil, "login", true)
}

func (c *BackendClient) challenge(ctx context.Context, provider, target string, token *string, purpose string, detailed bool) (Challenge, error) {
	if err := validateChallengeRequest(provider, target); err != nil {
		return Challenge{}, accountFailure(err, detailed)
	}
	value, err := requestJSON[Challenge](ctx, c, http.MethodPost, "/v1/auth/challenges", token, challengeBody{provider, target, purpose}, jsonPolicy(), detailed)
	if err == nil {
		err = accountFailure(validateChallenge(value), detailed)
	}
	return value, err
}

func accountFailure(err error, detailed bool) error {
	if err != nil && detailed {
		return Failure{Err: err.(Error)}
	}
	return err
}

func (c *BackendClient) Login(ctx context.Context, challenge, credential string) (Tokens, error) {
	return c.login(ctx, challenge, credential, nil, false)
}

func (c *BackendClient) LoginDetailed(ctx context.Context, challenge, credential string) (Tokens, error) {
	return c.login(ctx, challenge, credential, nil, true)
}

func (c *BackendClient) LinkChallenge(ctx context.Context, provider, target, token string) (Challenge, error) {
	return c.challenge(ctx, provider, target, &token, "link", true)
}

func (c *BackendClient) LinkLogin(ctx context.Context, challenge, credential, token string) (Tokens, error) {
	return c.login(ctx, challenge, credential, &token, true)
}

func (c *BackendClient) login(ctx context.Context, challenge, credential string, token *string, detailed bool) (Tokens, error) {
	if err := validateLoginRequest(challenge, credential); err != nil {
		return Tokens{}, accountFailure(err, detailed)
	}
	body := struct {
		ChallengeID string `json:"challenge_id"`
		Credential  string `json:"credential"`
	}{challenge, credential}
	value, err := requestJSON[Tokens](ctx, c, http.MethodPost, "/v1/auth/login", token, body, jsonPolicy(), detailed)
	if err == nil {
		err = accountFailure(validateTokens(value), detailed)
	}
	return value, err
}

func (c *BackendClient) Refresh(ctx context.Context, refreshToken string) (Tokens, error) {
	if !text.IsLowerHex(refreshToken, 64) {
		return Tokens{}, Invalid
	}
	body := struct {
		RefreshToken string `json:"refresh_token"`
	}{refreshToken}
	value, err := requestJSON[Tokens](ctx, c, http.MethodPost, "/v1/auth/refresh", nil, body, jsonPolicy(), false)
	if err == nil {
		err = validateTokens(value)
	}
	return value, err
}

func (c *BackendClient) Profile(ctx context.Context, accessToken string) (Profile, error) {
	if !text.IsLowerHex(accessToken, 64) {
		return Profile{}, Invalid
	}
	value, err := requestJSON[Profile](ctx, c, http.MethodGet, "/v1/users/me", &accessToken, nil, jsonPolicy(), false)
	if err == nil {
		err = validateProfile(value)
	}
	return value, err
}

func (c *BackendClient) Rename(ctx context.Context, displayName, accessToken string) error {
	if err := validateDisplayName(displayName); err != nil {
		return err
	}
	body := struct {
		DisplayName string `json:"display_name"`
	}{displayName}
	return c.empty(ctx, http.MethodPatch, "/v1/users/me", &accessToken, body)
}

func (c *BackendClient) Logout(ctx context.Context, accessToken string, all bool) error {
	body := struct {
		All bool `json:"all"`
	}{all}
	return c.empty(ctx, http.MethodPost, "/v1/auth/logout", &accessToken, body)
}

func (c *BackendClient) DeleteAccount(ctx context.Context, accessToken string) error {
	err := c.DeleteAccountDetailed(ctx, accessToken)
	if failure, ok := err.(Failure); ok {
		return failure.Err
	}
	return err
}

func (c *BackendClient) DeleteAccountDetailed(ctx context.Context, accessToken string) error {
	_, err := c.requestDetailed(ctx, http.MethodDelete, "/v1/users/me", &accessToken, nil, jsonPolicy())
	return err
}

func (c *BackendClient) DataDelete(ctx context.Context, sections []string, accessToken string) error {
	if !validDataSections(sections) || !text.IsLowerHex(accessToken, 64) {
		return Invalid
	}
	body, err := sjson.Marshal(struct {
		Sections []string `json:"sections"`
	}{Sections: sections})
	if err != nil {
		return Invalid
	}
	_, err = c.requestDetailed(ctx, http.MethodDelete, "/v1/users/me/data", &accessToken, body, jsonPolicy())
	return err
}

func validDataSections(sections []string) bool {
	if len(sections) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(sections))
	for _, section := range sections {
		switch section {
		case "preferences", "dictionary", "phrases", "clipboard", "voice":
		default:
			return false
		}
		if _, ok := seen[section]; ok {
			return false
		}
		seen[section] = struct{}{}
	}
	return true
}

func ValidDataSections(sections []string) bool {
	return validDataSections(sections)
}

func (c *BackendClient) empty(ctx context.Context, method, path string, token *string, body any) error {
	var data []byte
	var err error
	if body != nil {
		data, err = sjson.Marshal(body)
		if err != nil {
			return Invalid
		}
	}
	_, err = c.request(ctx, method, path, token, data, jsonPolicy())
	return err
}
