package account

import (
	"context"
	"errors"
)

type loginGeneration struct {
	userID     string
	generation uint64
}

func authenticatedWithUserAt[T any](ctx context.Context, session *Session, expected *loginGeneration, detailed bool, operation func(*BackendClient, string) (T, error)) (string, T, uint64, error) {
	var zero T
	var expectedUser *string
	if expected != nil {
		expectedUser = &expected.userID
	}
	userID, token, generation, err := session.CredentialsWithGeneration(ctx, nil, expectedUser)
	if err != nil {
		return "", zero, 0, accountFailure(err, detailed)
	}
	if expected != nil && expected.generation != generation {
		return "", zero, 0, accountFailure(Cancelled, detailed)
	}
	result, err := operation(session.api, token)
	unauthorized := err == Unauthorized
	if failure, ok := err.(Failure); ok {
		unauthorized = failure.IsUnauthorized()
	}
	if unauthorized {
		_, replacement, replacementGeneration, refreshError := session.CredentialsWithGeneration(ctx, &token, &userID)
		if refreshError != nil {
			return "", zero, 0, accountFailure(refreshError, detailed)
		}
		if replacementGeneration != generation {
			return "", zero, 0, accountFailure(Cancelled, detailed)
		}
		result, err = operation(session.api, replacement)
	}
	if err != nil {
		return "", zero, 0, err
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	if err := session.loadLocked(); err != nil {
		return "", zero, 0, accountFailure(err, detailed)
	}
	if session.state.generation != generation || session.state.saved == nil || session.state.saved.Tokens.User.ID != userID {
		return "", zero, 0, accountFailure(Cancelled, detailed)
	}
	return userID, result, generation, nil
}

func (s *Session) Profile(ctx context.Context) (Profile, error) {
	return s.profileForLogin(ctx, nil)
}

func (s *Session) profileForLogin(ctx context.Context, expected *loginGeneration) (Profile, error) {
	userID, profile, generation, err := authenticatedWithUserAt(ctx, s, expected, false, func(api *BackendClient, token string) (Profile, error) { return api.Profile(ctx, token) })
	if err != nil {
		return Profile{}, err
	}
	if err := validateProfile(profile); err != nil {
		return Profile{}, err
	}
	if profile.User.ID != userID {
		return Profile{}, Cancelled
	}
	if err := s.updateUser(ctx, profile.User, generation); err != nil {
		return Profile{}, err
	}
	return profile, nil
}

func (s *Session) Rename(ctx context.Context, displayName string) (Profile, error) {
	if err := validateDisplayName(displayName); err != nil {
		return Profile{}, err
	}
	userID, _, generation, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.Rename(ctx, displayName, token)
	})
	if err != nil {
		return Profile{}, err
	}
	return s.profileForLogin(ctx, &loginGeneration{userID, generation})
}

func (s *Session) DeleteAccount(ctx context.Context) error {
	return s.DeleteAccountWithCleanup(ctx, nil)
}

func (s *Session) DeleteAccountWithCleanup(ctx context.Context, cleanup func(*string)) error {
	userID, _, generation, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.DeleteAccount(ctx, token)
	})
	if err != nil {
		return err
	}
	return s.forgetAtGeneration(ctx, generation, &userID, cleanup)
}

func (s *Session) DeleteAccountDetailed(ctx context.Context) error {
	userID, _, generation, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.DeleteAccountDetailed(ctx, token)
	})
	if err != nil {
		return err
	}
	return accountFailure(s.forgetAtGeneration(ctx, generation, &userID, nil), true)
}

func (s *Session) DataDelete(ctx context.Context, sections []string) error {
	if !validDataSections(sections) {
		return Failure{Err: Invalid}
	}
	_, _, _, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.DataDelete(ctx, sections, token)
	})
	return err
}

func (s *Session) DataSummary(ctx context.Context) (DataSummary, error) {
	_, summary, _, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (DataSummary, error) {
		return api.DataSummary(ctx, token)
	})
	return summary, err
}

func (s *Session) DeleteAnonymousVoiceSamples(ctx context.Context, source AnonymousIdentitySource) error {
	sections := []string{"voice"}
	var stale error
	user, err := s.Status()
	if err != nil {
		return err
	} else if user != nil {
		err = s.DataDelete(ctx, sections)
		if err == nil {
			return nil
		}
		var failure Failure
		if !errors.As(err, &failure) || !failure.IsUnauthorized() && failure.Code() != "account_recent_login_required" {
			return err
		}
		stale = err
	}
	identityValue, err := source.Saved()
	if err != nil {
		return err
	}
	if identityValue == nil {
		return stale
	}
	identity := *identityValue
	if err := s.signInAnonymousDetailed(ctx, identity, func() (bool, error) {
		current, err := source.Saved()
		return current != nil && current.Subject == identity.Subject && current.Secret == identity.Secret, err
	}); err != nil {
		return err
	}
	return s.DataDelete(ctx, sections)
}

func (s *Session) updateUser(ctx context.Context, user User, generation uint64) error {
	return s.storage.WithRefreshLock(ctx, func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if err := s.loadLocked(); err != nil {
			return err
		}
		if s.state.generation != generation || s.state.saved == nil || s.state.saved.Tokens.User.ID != user.ID {
			return Cancelled
		}
		s.state.saved.Tokens.User = cloneUser(user)
		return s.storage.Save(*s.state.saved)
	})
}

// withOptionalAccount 固定请求开始时的登录状态。公开操作携带已有账号，访客请求没有匿名账号令牌。
func withOptionalAccount[T any](ctx context.Context, session *Session, requireLogin bool, operation func(*BackendClient, *string) (T, error)) (T, error) {
	var zero T
	identity, err := session.Status()
	if err != nil {
		return zero, err
	}
	if identity != nil {
		_, value, _, err := authenticatedWithUserAt(ctx, session, nil, false, func(api *BackendClient, token string) (T, error) {
			return operation(api, &token)
		})
		return value, err
	}
	if requireLogin {
		return zero, Unauthorized
	}
	value, err := operation(session.api, nil)
	if err != nil {
		return zero, err
	}
	err = session.WithCurrentIdentity(func(identity *SessionIdentity) error {
		if identity != nil {
			return Cancelled
		}
		return nil
	})
	if err != nil {
		return zero, err
	}
	return value, nil
}
