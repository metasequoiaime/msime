package account

import (
	"context"
	"math"
	"uuid"

	"msime/core/base/text"
)

func (s *Session) SignIn(ctx context.Context, challenge, credential string) (User, error) {
	return s.SignInWithCleanup(ctx, challenge, credential, nil)
}

// SignInWithCleanup 在存储和会话锁内清理旧账号，回调不得再次调用本会话。
func (s *Session) SignInWithCleanup(ctx context.Context, challenge, credential string, cleanup func(string)) (User, error) {
	if challenge == "" || !text.IsBoundedText(challenge, 256) || len(credential) != 6 || !text.IsASCIIDigits(credential) {
		return User{}, Invalid
	}
	return s.signInExchanging(ctx, func() (Tokens, error) { return s.api.Login(ctx, challenge, credential) }, nil, cleanup)
}

func (s *Session) SignInApple(ctx context.Context, challenge, credential string) (User, error) {
	return s.SignInAppleWithCleanup(ctx, challenge, credential, nil)
}

func (s *Session) SignInAppleWithCleanup(ctx context.Context, challenge, credential string, cleanup func(string)) (User, error) {
	if err := validateLoginRequest(challenge, credential); err != nil {
		return User{}, err
	}
	return s.signInExchanging(ctx, func() (Tokens, error) { return s.api.Login(ctx, challenge, credential) }, nil, cleanup)
}

func (s *Session) signInExchanging(ctx context.Context, exchange func() (Tokens, error), stillCurrent func() (bool, error), cleanup func(string)) (User, error) {
	s.mu.Lock()
	version, err := s.state.nextGeneration()
	if err == nil {
		s.state.refresh = nil
	}
	s.mu.Unlock()
	if err != nil {
		return User{}, err
	}
	tokens, err := exchange()
	if err != nil {
		return User{}, err
	}
	if err := validateTokens(tokens); err != nil {
		return User{}, err
	}
	id := uuid.NewV4()
	value, err := savedSession(tokens, &id)
	if err != nil {
		return User{}, err
	}
	err = s.storage.WithRefreshLock(ctx, func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.state.generation != version {
			return Cancelled
		}
		var previous *string
		if s.loadLocked() == nil && s.state.saved != nil {
			userID := s.state.saved.Tokens.User.ID
			previous = &userID
		}
		if s.state.generation != version {
			return Cancelled
		}
		if stillCurrent != nil {
			current, err := stillCurrent()
			if err != nil {
				return err
			}
			if !current {
				return Cancelled
			}
		}
		if err := s.storage.Save(*value); err != nil {
			return err
		}
		s.state.saved, s.state.loaded = value, true
		if previous != nil && *previous != value.Tokens.User.ID && cleanup != nil {
			cleanup(*previous)
		}
		return nil
	})
	if err != nil {
		return User{}, err
	}
	return cloneUser(value.Tokens.User), nil
}

func (s *Session) cleanupTicket() (*string, uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var owner *string
	if s.loadLocked() == nil && s.state.saved != nil {
		value := s.state.saved.Tokens.User.ID
		owner = &value
	}
	return owner, s.state.generation
}

func (s *Session) Forget(ctx context.Context) error {
	return s.ForgetWithCleanup(ctx, nil)
}

// ForgetWithCleanup 在身份仍稳定时清理宿主状态，回调不得再次调用本会话。
func (s *Session) ForgetWithCleanup(ctx context.Context, cleanup func(*string)) error {
	owner, generation := s.cleanupTicket()
	return s.forgetAtGeneration(ctx, generation, owner, cleanup)
}

func (s *Session) forgetAtGeneration(ctx context.Context, generation uint64, expectedUserID *string, cleanup func(*string)) error {
	return s.storage.WithRefreshLock(ctx, func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.state.generation != generation {
			return Cancelled
		}
		var owner *string
		if s.loadLocked() == nil && s.state.saved != nil {
			value := s.state.saved.Tokens.User.ID
			owner = &value
		}
		if s.state.generation != generation || expectedUserID != nil && owner != nil && *owner != *expectedUserID {
			return Cancelled
		}
		if owner == nil {
			owner = expectedUserID
		}
		if s.state.generation < math.MaxUint64 {
			s.state.generation++
		}
		s.state.refresh = nil
		s.state.saved, s.state.loaded = nil, true
		if err := s.storage.Clear(); err != nil {
			return err
		}
		if cleanup != nil {
			cleanup(owner)
		}
		return nil
	})
}

func (s *Session) Logout(ctx context.Context, all bool) error {
	return s.LogoutWithCleanup(ctx, all, nil)
}

func (s *Session) LogoutWithCleanup(ctx context.Context, all bool, cleanup func(*string)) error {
	owner, generation := s.cleanupTicket()
	token, err := s.AccessToken(ctx, nil)
	if err != nil {
		if cleanupError := s.forgetAtGeneration(ctx, generation, owner, cleanup); cleanupError != nil {
			return cleanupError
		}
		return err
	}
	if err := s.forgetAtGeneration(ctx, generation, owner, cleanup); err != nil {
		return err
	}
	return s.api.Logout(ctx, token, all)
}
