package account

import (
	"context"
	"uuid"

	"msime/core/base/text"
)

func (s *Session) LinkRequestCode(ctx context.Context, provider, target string) (Challenge, error) {
	if provider != "email" || validateProviderTarget(provider, target) != nil {
		return Challenge{}, accountFailure(Invalid, true)
	}
	_, challenge, _, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (Challenge, error) {
		return api.LinkChallenge(ctx, provider, target, token)
	})
	if err == nil {
		err = accountFailure(validateChallenge(challenge), true)
	}
	return challenge, err
}

func (s *Session) LinkGoogleIDTokenChallenge(ctx context.Context) (Challenge, error) {
	_, challenge, _, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (Challenge, error) {
		return api.LinkChallenge(ctx, "google", "", token)
	})
	if err != nil {
		return Challenge{}, err
	}
	if err := validateChallenge(challenge); err != nil {
		return Challenge{}, accountFailure(err, true)
	}
	if challenge.Nonce == nil || *challenge.Nonce == "" {
		return Challenge{}, accountFailure(Unavailable, true)
	}
	return challenge, nil
}

func (s *Session) LinkAppleWebStart(ctx context.Context, app string) (AppleWebSignIn, error) {
	if !validAppleWebApp(app) {
		return AppleWebSignIn{}, accountFailure(Invalid, true)
	}
	verifier, err := newCodeVerifier()
	if err != nil {
		return AppleWebSignIn{}, accountFailure(err, true)
	}
	_, challenge, _, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (AppleWebChallenge, error) {
		return api.AppleWebLinkChallenge(ctx, codeChallenge(verifier), app, token)
	})
	if err != nil {
		return AppleWebSignIn{}, err
	}
	if err := validateAppleWebChallenge(challenge); err != nil {
		return AppleWebSignIn{}, accountFailure(err, true)
	}
	return AppleWebSignIn{AuthorizationURL: challenge.AuthorizationURL, ExpiresIn: challenge.ExpiresIn, CodeVerifier: verifier}, nil
}

func (s *Session) LinkEmail(ctx context.Context, challenge, code string) (User, error) {
	if challenge == "" || !text.IsBoundedText(challenge, 256) || len(code) != 6 || !text.IsASCIIDigits(code) {
		return User{}, accountFailure(Invalid, true)
	}
	return s.linkExchanging(ctx, func(api *BackendClient, token string) (Tokens, error) {
		return api.LinkLogin(ctx, challenge, code, token)
	})
}

func (s *Session) LinkGoogleIDToken(ctx context.Context, challenge, credential string) (User, error) {
	if err := validateGoogleIDTokenLogin(challenge, credential); err != nil {
		return User{}, accountFailure(err, true)
	}
	return s.linkExchanging(ctx, func(api *BackendClient, token string) (Tokens, error) {
		return api.LinkLogin(ctx, challenge, credential, token)
	})
}

func (s *Session) LinkAppleWeb(ctx context.Context, grant, verifier string) (User, error) {
	if !validBase64URLToken(grant) || !validCodeVerifier(verifier) {
		return User{}, accountFailure(Invalid, true)
	}
	return s.linkExchanging(ctx, func(api *BackendClient, token string) (Tokens, error) {
		return api.AppleWebLinkLogin(ctx, grant, verifier, token)
	})
}

func (s *Session) linkExchanging(ctx context.Context, exchange func(*BackendClient, string) (Tokens, error)) (User, error) {
	user, token, generation, err := s.CredentialsWithGeneration(ctx, nil, nil)
	if err != nil {
		return User{}, accountFailure(err, true)
	}
	// 401 也可能表示验证码错误，完成绑定不走通用鉴权重试，以免多消耗一次 challenge。
	tokens, err := exchange(s.api, token)
	if err != nil {
		return User{}, err
	}
	if err := validateTokens(tokens); err != nil {
		return User{}, accountFailure(err, true)
	}
	if tokens.User.ID != user {
		return User{}, accountFailure(Unavailable, true)
	}
	id := uuid.NewV4()
	value, err := savedSession(tokens, &id)
	if err != nil {
		return User{}, accountFailure(err, true)
	}
	err = s.storage.WithRefreshLock(ctx, func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if err := s.loadLocked(); err != nil {
			return err
		}
		if s.state.generation != generation || s.state.saved == nil || s.state.saved.Tokens.User.ID != user {
			return Cancelled
		}
		if _, err := s.state.nextGeneration(); err != nil {
			return err
		}
		s.state.refresh = nil
		if err := s.storage.Save(*value); err != nil {
			return err
		}
		s.state.saved, s.state.loaded = value, true
		return nil
	})
	if err != nil {
		return User{}, accountFailure(err, true)
	}
	return cloneUser(value.Tokens.User), nil
}
