package account

import (
	"context"
	"math"
	"uuid"
)

type refreshFlight struct {
	done  chan struct{}
	token string
	err   error
}

func (flight *refreshFlight) wait(ctx context.Context) (string, error) {
	select {
	case <-ctx.Done():
		return "", Cancelled
	case <-flight.done:
		return flight.token, flight.err
	}
}

func usableSession(saved *SavedSession, rejected *string) bool {
	now, err := unixMS()
	if err != nil || now > math.MaxUint64-30000 {
		now = math.MaxUint64
	} else {
		now += 30000
	}
	return saved.ExpiresAtUnixMS > now && (rejected == nil || *rejected != saved.Tokens.AccessToken)
}

func (s *Session) AccessToken(ctx context.Context, rejectedToken *string) (string, error) {
	s.mu.Lock()
	if err := s.loadLocked(); err != nil {
		s.mu.Unlock()
		return "", err
	}
	current := s.state.saved
	if current == nil {
		s.mu.Unlock()
		return "", Unauthorized
	}
	if usableSession(current, rejectedToken) {
		token := current.Tokens.AccessToken
		s.mu.Unlock()
		return token, nil
	}
	if flight := s.state.refresh; flight != nil {
		s.mu.Unlock()
		return flight.wait(ctx)
	}
	if s.state.generation == math.MaxUint64 {
		s.mu.Unlock()
		return "", Unavailable
	}
	version, refreshToken := s.state.generation, current.Tokens.RefreshToken
	flight := &refreshFlight{done: make(chan struct{})}
	s.state.refresh = flight
	s.mu.Unlock()
	var token string
	err := s.storage.WithRefreshLock(ctx, func() error {
		var err error
		token, err = s.refreshHoldingLock(ctx, refreshToken, rejectedToken, version)
		return err
	})
	s.mu.Lock()
	if s.state.refresh == flight {
		s.state.refresh = nil
	}
	s.mu.Unlock()
	flight.token, flight.err = token, err
	close(flight.done)
	return token, err
}

func (s *Session) refreshHoldingLock(ctx context.Context, expected string, rejectedToken *string, version uint64) (string, error) {
	shared := s.storage.SharedAcrossProcesses()
	refreshToken := expected
	if shared {
		stored, err := s.stored()
		if err != nil {
			return "", err
		}
		s.mu.Lock()
		if s.state.generation != version {
			s.mu.Unlock()
			return "", Cancelled
		}
		if stored == nil {
			err := s.installStoredLocked(nil)
			s.mu.Unlock()
			if err != nil {
				return "", err
			}
			return "", Unauthorized
		}
		if stored.Tokens.RefreshToken != expected {
			changed := !sameLogin(s.state.saved, stored)
			if err := s.installStoredLocked(stored); err != nil {
				s.mu.Unlock()
				return "", err
			}
			if changed {
				s.mu.Unlock()
				return "", Cancelled
			}
			refreshToken = stored.Tokens.RefreshToken
			if usableSession(stored, rejectedToken) {
				token := stored.Tokens.AccessToken
				s.mu.Unlock()
				return token, nil
			}
		}
		s.mu.Unlock()
	}
	s.mu.Lock()
	var currentID *uuid.UUID
	if saved := s.state.saved; saved != nil && saved.SessionID != nil {
		id := *saved.SessionID
		currentID = &id
	}
	s.mu.Unlock()
	tokens, apiError := s.api.Refresh(ctx, refreshToken)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.generation != version {
		return "", Cancelled
	}
	if apiError == nil {
		if err := validateTokens(tokens); err != nil {
			return "", err
		}
		value, err := savedSession(tokens, currentID)
		if err != nil {
			return "", err
		}
		if shared {
			current, err := s.stored()
			if err != nil {
				return "", err
			}
			if current == nil {
				if err := s.installStoredLocked(nil); err != nil {
					return "", err
				}
				return "", Unauthorized
			}
			if current.Tokens.RefreshToken != refreshToken || current.Tokens.User.ID != value.Tokens.User.ID || !sameSessionID(current.SessionID, currentID) {
				if err := s.installStoredLocked(current); err != nil {
					return "", err
				}
				return "", Cancelled
			}
		}
		if err := s.storage.Save(*value); err != nil {
			return "", err
		}
		s.state.saved, s.state.loaded = value, true
		return value.Tokens.AccessToken, nil
	}
	if apiError == Unauthorized {
		if shared {
			stored, err := s.stored()
			if err == nil && stored != nil && stored.Tokens.RefreshToken != refreshToken {
				changed := !sameLogin(s.state.saved, stored)
				if err := s.installStoredLocked(stored); err != nil {
					return "", err
				}
				if changed {
					return "", Cancelled
				}
				if usableSession(stored, rejectedToken) {
					return stored.Tokens.AccessToken, nil
				}
				return "", Unauthorized
			}
		}
		s.state.saved, s.state.loaded = nil, true
		if err := s.storage.Clear(); err != nil {
			return "", err
		}
	}
	return "", apiError
}

func sameSessionID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
