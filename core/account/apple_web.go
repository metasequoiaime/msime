package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"

	"msime/core/base/serde"
	"msime/core/base/text"
	"msime/core/base/weburl"
	"msime/core/prefs"
)

type AppleWebChallenge struct {
	_                serde.Serde `serde:"AccountAppleWebChallenge"`
	AuthorizationURL string      `serde:"authorization_url" json:"authorization_url"`
	ExpiresIn        uint64      `serde:"expires_in" json:"expires_in"`
}

type AppleWebSignIn struct {
	AuthorizationURL string
	ExpiresIn        uint64
	CodeVerifier     string
}

func newCodeVerifier() (string, error) {
	var data [32]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", Unavailable
	}
	return base64.RawURLEncoding.EncodeToString(data[:]), nil
}

func codeChallenge(verifier string) string {
	digest := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

func validCodeVerifier(value string) bool {
	if len(value) < 43 || len(value) > 128 {
		return false
	}
	for i := range len(value) {
		if b := value[i]; !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == '.' || b == '_' || b == '~') {
			return false
		}
	}
	return true
}

// ValidAppleWebLogin 校验 Apple Web 登录完成请求中的授权码和 PKCE verifier。
func ValidAppleWebLogin(grant, verifier string) bool {
	return validBase64URLToken(grant) && validCodeVerifier(verifier)
}

func validBase64URLToken(value string) bool {
	if len(value) != 43 {
		return false
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(value)
	return err == nil && len(decoded) == 32
}

func validAppleWebApp(value string) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	for label := range strings.SplitSeq(value, ".") {
		if label == "" || label[0] < 'a' || label[0] > 'z' {
			return false
		}
		for i := range len(label) {
			if b := label[i]; !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_') {
				return false
			}
		}
	}
	return true
}

// ValidAppleWebApp 校验 Apple Web 登录使用的应用标识。
func ValidAppleWebApp(value string) bool {
	return validAppleWebApp(value)
}

func validateAppleWebChallenge(challenge AppleWebChallenge) error {
	value := challenge.AuthorizationURL
	if challenge.ExpiresIn == 0 || !text.IsBoundedText(value, 4096) || !strings.HasPrefix(value, "https://appleid.apple.com/") {
		return Unavailable
	}
	for i := range len(value) {
		if b := value[i]; b <= ' ' || b >= 0x7f || strings.ContainsRune("\"'`|<>\\", rune(b)) {
			return Unavailable
		}
	}
	parsed, err := weburl.Parse(value)
	if err != nil {
		return Unavailable
	}
	host, _ := parsed.Host()
	_, port := parsed.Port()
	states := parsed.QueryValues("state")
	if !prefs.ValidEndpointShape(value, parsed, "https") || host != "appleid.apple.com" || port || parsed.Path() != "/auth/authorize" || len(states) != 1 || states[0] == "" {
		return Unavailable
	}
	return nil
}

func (c *BackendClient) AppleWebChallenge(ctx context.Context, challenge, app string) (AppleWebChallenge, error) {
	return c.appleWebChallenge(ctx, challenge, app, nil, "login", false)
}

func (c *BackendClient) AppleWebLinkChallenge(ctx context.Context, challenge, app, token string) (AppleWebChallenge, error) {
	return c.appleWebChallenge(ctx, challenge, app, &token, "link", true)
}

func (c *BackendClient) appleWebChallenge(ctx context.Context, challenge, app string, token *string, purpose string, detailed bool) (AppleWebChallenge, error) {
	if !validBase64URLToken(challenge) || !validAppleWebApp(app) {
		return AppleWebChallenge{}, accountFailure(Invalid, detailed)
	}
	body := struct {
		Challenge string `json:"code_challenge"`
		Method    string `json:"code_challenge_method"`
		App       string `json:"app"`
		Purpose   string `json:"purpose"`
	}{challenge, "S256", app, purpose}
	value, err := requestJSON[AppleWebChallenge](ctx, c, http.MethodPost, "/v1/auth/apple/web", token, body, jsonPolicy(), detailed)
	if err == nil {
		err = accountFailure(validateAppleWebChallenge(value), detailed)
	}
	return value, err
}

func (c *BackendClient) AppleWebLogin(ctx context.Context, grant, verifier string) (Tokens, error) {
	return c.appleWebLogin(ctx, grant, verifier, nil, false)
}

func (c *BackendClient) AppleWebLinkLogin(ctx context.Context, grant, verifier, token string) (Tokens, error) {
	return c.appleWebLogin(ctx, grant, verifier, &token, true)
}

func (c *BackendClient) appleWebLogin(ctx context.Context, grant, verifier string, token *string, detailed bool) (Tokens, error) {
	if !validBase64URLToken(grant) || !validCodeVerifier(verifier) {
		return Tokens{}, accountFailure(Invalid, detailed)
	}
	body := struct {
		Grant    string `json:"grant"`
		Verifier string `json:"code_verifier"`
	}{grant, verifier}
	value, err := requestJSON[Tokens](ctx, c, http.MethodPost, "/v1/auth/apple/web/login", token, body, jsonPolicy(), detailed)
	if err == nil {
		err = accountFailure(validateTokens(value), detailed)
	}
	return value, err
}

func (s *Session) AppleWebStart(ctx context.Context, app string) (AppleWebSignIn, error) {
	if !validAppleWebApp(app) {
		return AppleWebSignIn{}, Invalid
	}
	verifier, err := newCodeVerifier()
	if err != nil {
		return AppleWebSignIn{}, err
	}
	challenge, err := s.api.AppleWebChallenge(ctx, codeChallenge(verifier), app)
	if err != nil {
		return AppleWebSignIn{}, err
	}
	if err := validateAppleWebChallenge(challenge); err != nil {
		return AppleWebSignIn{}, err
	}
	return AppleWebSignIn{AuthorizationURL: challenge.AuthorizationURL, ExpiresIn: challenge.ExpiresIn, CodeVerifier: verifier}, nil
}

func (s *Session) SignInAppleWeb(ctx context.Context, grant, verifier string) (User, error) {
	if !validBase64URLToken(grant) || !validCodeVerifier(verifier) {
		return User{}, Invalid
	}
	return s.signInExchanging(ctx, func() (Tokens, error) { return s.api.AppleWebLogin(ctx, grant, verifier) }, nil, nil)
}
