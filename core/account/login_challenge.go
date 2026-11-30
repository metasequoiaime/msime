package account

import (
	"context"
	"strings"

	"msime/core/base/text"
)

func (s *Session) AppleChallenge(ctx context.Context) (Challenge, error) {
	return s.nonceChallenge(ctx, "apple")
}

func (s *Session) GoogleIDTokenChallenge(ctx context.Context) (Challenge, error) {
	return s.nonceChallenge(ctx, "google")
}

func (s *Session) HuaweiChallenge(ctx context.Context) (Challenge, error) {
	return s.nonceChallenge(ctx, "huawei")
}

func (s *Session) nonceChallenge(ctx context.Context, provider string) (Challenge, error) {
	challenge, err := s.api.Challenge(ctx, provider, "")
	if err != nil {
		return Challenge{}, err
	}
	if err := validateChallenge(challenge); err != nil {
		return Challenge{}, err
	}
	if challenge.Nonce == nil || *challenge.Nonce == "" {
		return Challenge{}, Unavailable
	}
	return challenge, nil
}

func validateGoogleLogin(challenge, credential string) error {
	if challenge == "" || !text.IsBoundedText(challenge, 256) || credential == "" || len(credential) > 2048 || !text.IsASCIIGraphic(credential) {
		return Invalid
	}
	return nil
}

func validateGoogleIDTokenLogin(challenge, credential string) error {
	if challenge == "" || !text.IsBoundedText(challenge, 256) || len(credential) > 12000 {
		return Invalid
	}
	segments := strings.Split(credential, ".")
	if len(segments) != 3 {
		return Invalid
	}
	for _, segment := range segments {
		if segment == "" {
			return Invalid
		}
		for i := range len(segment) {
			if b := segment[i]; !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == '_') {
				return Invalid
			}
		}
	}
	return nil
}

func (s *Session) SignInGoogle(ctx context.Context, challenge, credential string) (User, error) {
	if err := validateGoogleLogin(challenge, credential); err != nil {
		return User{}, err
	}
	return s.signInExchanging(ctx, func() (Tokens, error) { return s.api.Login(ctx, challenge, credential) }, nil, nil)
}

// SignInGoogleIDToken 只检查原三段非空 base64url 字符形状；签名与 challenge nonce 由服务端验证。
func (s *Session) SignInGoogleIDToken(ctx context.Context, challenge, credential string) (User, error) {
	if err := validateGoogleIDTokenLogin(challenge, credential); err != nil {
		return User{}, err
	}
	return s.signInExchanging(ctx, func() (Tokens, error) { return s.api.Login(ctx, challenge, credential) }, nil, nil)
}

// SignInHuaweiIDToken 只检查 ID token 的三段 base64url 字符形状，签名、受众和 challenge nonce 由服务端验证。
func (s *Session) SignInHuaweiIDToken(ctx context.Context, challenge, credential string) (User, error) {
	if err := validateGoogleIDTokenLogin(challenge, credential); err != nil {
		return User{}, err
	}
	return s.signInExchanging(ctx, func() (Tokens, error) { return s.api.Login(ctx, challenge, credential) }, nil, nil)
}
