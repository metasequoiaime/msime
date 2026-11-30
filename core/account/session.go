package account

import (
	"context"
	"math"
	"sync"
	"time"
	"uuid"
)

type sessionState struct {
	loaded     bool
	saved      *SavedSession
	generation uint64
	refresh    *refreshFlight
}

// Session 持有登录代次与进程内单次刷新；共享存储每次访问都重读，刷新锁始终先于会话互斥锁获取。
type Session struct {
	api      *BackendClient
	storage  SessionStorage
	engine   E2ECodec
	mu       sync.Mutex
	state    sessionState
	googleMu sync.Mutex
	google   *googleSignIn
}

func NewSession(api *BackendClient, storage SessionStorage) *Session {
	return &Session{api: api, storage: storage}
}

func cloneUser(user User) User {
	if user.Email != nil {
		value := *user.Email
		user.Email = &value
	}
	if user.AvatarURL != nil {
		value := *user.AvatarURL
		user.AvatarURL = &value
	}
	return user
}

func cloneSaved(saved SavedSession) SavedSession {
	saved.Tokens.User = cloneUser(saved.Tokens.User)
	if saved.SessionID != nil {
		id := *saved.SessionID
		saved.SessionID = &id
	}
	return saved
}

func unixMS() (uint64, error) {
	now := time.Now().UnixMilli()
	if now < 0 {
		return 0, Unavailable
	}
	return uint64(now), nil
}

func savedSession(tokens Tokens, id *uuid.UUID) (*SavedSession, error) {
	now, err := unixMS()
	if err != nil || tokens.ExpiresIn > math.MaxUint64/1000 {
		return nil, Unavailable
	}
	duration := tokens.ExpiresIn * 1000
	if now > math.MaxUint64-duration {
		return nil, Unavailable
	}
	saved := cloneSaved(SavedSession{Tokens: tokens, ExpiresAtUnixMS: now + duration, SessionID: id})
	return &saved, nil
}

func validateSavedSession(saved SavedSession) error {
	if validateTokens(saved.Tokens) != nil {
		return Storage
	}
	now, err := unixMS()
	if err != nil {
		return err
	}
	const duration = maxSessionSeconds * 1000
	if now > math.MaxUint64-duration || saved.ExpiresAtUnixMS > now+duration {
		return Storage
	}
	return nil
}

func (state *sessionState) nextGeneration() (uint64, error) {
	if state.generation >= math.MaxUint64-1 {
		return 0, Unavailable
	}
	state.generation++
	return state.generation, nil
}

func sameLogin(a, b *SavedSession) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if a.Tokens.User.ID != b.Tokens.User.ID {
		return false
	}
	if a.SessionID == nil || b.SessionID == nil {
		return a.SessionID == nil && b.SessionID == nil
	}
	return *a.SessionID == *b.SessionID
}

func (s *Session) stored() (*SavedSession, error) {
	saved, err := s.storage.Load()
	if err != nil {
		return nil, err
	}
	if saved != nil {
		if err := validateSavedSession(*saved); err != nil {
			return nil, err
		}
		owned := cloneSaved(*saved)
		saved = &owned
	}
	return saved, nil
}

// installStoredLocked 在发布外部快照之前失效旧登录；失败时保留原缓存，避免旧票据授权新登录。
func (s *Session) installStoredLocked(stored *SavedSession) error {
	if s.state.loaded && !sameLogin(s.state.saved, stored) {
		if _, err := s.state.nextGeneration(); err != nil {
			return err
		}
	}
	s.state.saved, s.state.loaded = stored, true
	return nil
}

func (s *Session) loadLocked() error {
	if !s.state.loaded || s.storage.SharedAcrossProcesses() {
		stored, err := s.stored()
		if err != nil {
			return err
		}
		return s.installStoredLocked(stored)
	}
	return nil
}

func (s *Session) Status() (*User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return nil, err
	}
	if s.state.saved == nil {
		return nil, nil
	}
	user := cloneUser(s.state.saved.Tokens.User)
	return &user, nil
}

func (s *Session) Providers(ctx context.Context) (map[string]bool, error) {
	return s.api.Providers(ctx)
}

func (s *Session) RequestCode(ctx context.Context, provider, target string) (Challenge, error) {
	if err := validateProviderTarget(provider, target); err != nil {
		return Challenge{}, err
	}
	return s.api.Challenge(ctx, provider, target)
}

func (s *Session) RequestCodeDetailed(ctx context.Context, provider, target string) (Challenge, error) {
	if err := validateProviderTarget(provider, target); err != nil {
		return Challenge{}, accountFailure(err, true)
	}
	challenge, err := s.api.ChallengeDetailed(ctx, provider, target)
	if err == nil {
		err = accountFailure(validateChallenge(challenge), true)
	}
	return challenge, err
}

func (s *Session) ensureSessionID(ctx context.Context) error {
	s.mu.Lock()
	if err := s.loadLocked(); err != nil {
		s.mu.Unlock()
		return err
	}
	missing := s.state.saved != nil && s.state.saved.SessionID == nil
	s.mu.Unlock()
	if !missing {
		return nil
	}
	return s.storage.WithRefreshLock(ctx, func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if err := s.loadLocked(); err != nil {
			return err
		}
		if current := s.state.saved; current != nil && current.SessionID == nil {
			migrated := cloneSaved(*current)
			id := uuid.NewV4()
			migrated.SessionID = &id
			if err := s.storage.Save(migrated); err != nil {
				return err
			}
			s.state.saved = &migrated
		}
		return nil
	})
}

func (s *Session) CredentialsWithGeneration(ctx context.Context, rejectedToken, expectedUserID *string) (string, string, uint64, error) {
	if err := s.ensureSessionID(ctx); err != nil {
		return "", "", 0, err
	}
	s.mu.Lock()
	err := s.loadLocked()
	if err == nil && expectedUserID != nil && (s.state.saved == nil || s.state.saved.Tokens.User.ID != *expectedUserID) {
		err = Cancelled
	}
	s.mu.Unlock()
	if err != nil {
		return "", "", 0, err
	}
	token, err := s.AccessToken(ctx, rejectedToken)
	if err != nil {
		return "", "", 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return "", "", 0, err
	}
	saved := s.state.saved
	if saved == nil || saved.Tokens.AccessToken != token || expectedUserID != nil && saved.Tokens.User.ID != *expectedUserID {
		return "", "", 0, Cancelled
	}
	return saved.Tokens.User.ID, token, s.state.generation, nil
}

func (s *Session) Credentials(ctx context.Context, rejectedToken, expectedUserID *string) (string, string, error) {
	user, token, _, err := s.CredentialsWithGeneration(ctx, rejectedToken, expectedUserID)
	return user, token, err
}

// WithGeneration 在会话互斥锁内执行本地副作用，回调不得再次调用本会话。
func (s *Session) WithGeneration(generation uint64, expectedUserID *string, operation func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return err
	}
	if s.state.generation != generation || expectedUserID != nil && (s.state.saved == nil || s.state.saved.Tokens.User.ID != *expectedUserID) {
		return Cancelled
	}
	return operation()
}

type SessionIdentity struct {
	UserID     string
	Generation uint64
	SessionID  uuid.UUID
}

// WithCurrentIdentity 在会话互斥锁内读取当前身份并执行本地操作；未登录时交回 nil，回调不得再次调用本会话。
func (s *Session) WithCurrentIdentity(operation func(*SessionIdentity) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return err
	}
	var identity *SessionIdentity
	if saved := s.state.saved; saved != nil {
		identity = &SessionIdentity{UserID: saved.Tokens.User.ID, Generation: s.state.generation}
		if saved.SessionID != nil {
			identity.SessionID = *saved.SessionID
		}
	}
	return operation(identity)
}

// WithLockedCurrentIdentity 在刷新锁下核对当前登录，回调可以原子提交依赖该登录的文件变更。
func (s *Session) WithLockedCurrentIdentity(ctx context.Context, operation func(*SessionIdentity) error) error {
	return s.storage.WithRefreshLock(ctx, func() error {
		return s.WithCurrentIdentity(operation)
	})
}
