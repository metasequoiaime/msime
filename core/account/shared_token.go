package account

import "context"

type SharedAccessToken struct {
	AccessToken string `json:"access_token"`
	UserID      string `json:"user_id"`
	Anonymous   bool   `json:"anonymous"`
}

// SharedAccessTokenIn 优先登录账号，只在未登录或会话已撤销时退回匿名账号；绑定用户时不跨账号回退。
func SharedAccessTokenIn(ctx context.Context, account, anonymous *Session, rejectedToken, expectedUserID *string) (SharedAccessToken, error) {
	credentials := func(session *Session, isAnonymous bool) (SharedAccessToken, error) {
		user, token, err := session.Credentials(ctx, rejectedToken, expectedUserID)
		return SharedAccessToken{AccessToken: token, UserID: user, Anonymous: isAnonymous}, err
	}
	if expectedUserID != nil {
		for _, candidate := range []struct {
			session   *Session
			anonymous bool
		}{{account, false}, {anonymous, true}} {
			user, err := candidate.session.Status()
			if err != nil {
				return SharedAccessToken{}, err
			}
			if user != nil && user.ID == *expectedUserID {
				return credentials(candidate.session, candidate.anonymous)
			}
		}
		return SharedAccessToken{}, Cancelled
	}
	if token, err := credentials(account, false); err != Unauthorized {
		return token, err
	}
	return credentials(anonymous, true)
}

// WithSharedAccessToken 只在同一账号内以被拒令牌刷新一次；它不隐式注册匿名账号。
func WithSharedAccessToken[T any](ctx context.Context, account, anonymous *Session, expectedUserID *string, operation func(*BackendClient, string) (T, error)) (T, SharedAccessToken, error) {
	var zero T
	bound := func(err error) error {
		if expectedUserID != nil && err == Cancelled {
			return IdentityChanged()
		}
		return accountFailure(err, true)
	}
	token, err := SharedAccessTokenIn(ctx, account, anonymous, nil, expectedUserID)
	if err != nil {
		return zero, SharedAccessToken{}, bound(err)
	}
	api := func(token SharedAccessToken) *BackendClient {
		if token.Anonymous {
			return anonymous.api
		}
		return account.api
	}
	result, err := operation(api(token), token.AccessToken)
	if failure, ok := err.(Failure); ok && failure.IsUnauthorized() {
		replacement, err := SharedAccessTokenIn(ctx, account, anonymous, &token.AccessToken, &token.UserID)
		if err != nil {
			return zero, SharedAccessToken{}, bound(err)
		}
		result, err = operation(api(replacement), replacement.AccessToken)
		if err != nil {
			return zero, SharedAccessToken{}, err
		}
		return result, replacement, nil
	}
	if err != nil {
		return zero, SharedAccessToken{}, err
	}
	return result, token, nil
}
