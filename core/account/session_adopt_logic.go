package account

import (
	"context"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
)

// SessionAdoptSource 标记发布会话的一方。
type SessionAdoptSource uint8

const (
	SessionAdoptSettings SessionAdoptSource = iota
	SessionAdoptKeyboard
)

// SessionAdoptOutcome 是跨沙箱会话镜像的本地结果。
type SessionAdoptOutcome uint8

const (
	SessionAdopted SessionAdoptOutcome = iota
	SessionUnchanged
	SessionLocalUnreadable
	SessionCleared
)

func (o SessionAdoptOutcome) String() string {
	switch o {
	case SessionAdopted:
		return "adopted"
	case SessionCleared:
		return "cleared"
	default:
		return "unchanged"
	}
}

// AdoptSession 按发布方和登录会话的规则采用另一沙箱的会话。
func (s *Session) AdoptSession(ctx context.Context, published *SavedSession, from SessionAdoptSource) (SessionAdoptOutcome, error) {
	return s.adoptSession(ctx, published, from, false, "", nil, false)
}

// AdoptAnonymousSession 采用匿名会话。提供 identityPath 时，匿名身份文件也随会话切换。
func (s *Session) AdoptAnonymousSession(ctx context.Context, published *SavedSession, from SessionAdoptSource, directory string, identity *AnonymousIdentity, identityPath bool) (SessionAdoptOutcome, error) {
	return s.adoptSession(ctx, published, from, true, directory, identity, identityPath)
}

func (s *Session) adoptSession(ctx context.Context, published *SavedSession, from SessionAdoptSource, anonymous bool, identityDirectory string, publishedIdentity *AnonymousIdentity, identityPath bool) (SessionAdoptOutcome, error) {
	if published != nil {
		if err := validateSavedSession(*published); err != nil {
			return SessionUnchanged, err
		}
		copy := cloneSaved(*published)
		published = &copy
	}
	outcome := SessionUnchanged
	err := s.storage.WithRefreshLock(ctx, func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		local, localErr := s.stored()
		if published == nil {
			if anonymous || from == SessionAdoptKeyboard {
				return nil
			}
			hadSession := localErr != nil || local != nil
			if s.state.loaded && s.state.saved != nil {
				hadSession = true
			}
			if err := s.storage.Clear(); err != nil {
				return err
			}
			if hadSession {
				if _, err := s.state.nextGeneration(); err != nil {
					return err
				}
				s.state.refresh = nil
			}
			s.state.saved, s.state.loaded = nil, true
			if hadSession {
				outcome = SessionCleared
			}
			return nil
		}

		sameUser := localErr == nil && local != nil && local.Tokens.User.ID == published.Tokens.User.ID
		adopt := false
		switch {
		case sameUser:
			adopt = published.ExpiresAtUnixMS > local.ExpiresAtUnixMS
		case localErr != nil || local == nil:
			adopt = anonymous || from == SessionAdoptSettings
		default:
			adopt = from == SessionAdoptSettings
		}
		if !adopt {
			if localErr != nil {
				outcome = SessionLocalUnreadable
			}
			return nil
		}

		var restore func()
		if identityPath {
			var err error
			restore, err = replaceAnonymousIdentity(identityDirectory, publishedIdentity, !sameUser)
			if err != nil {
				return err
			}
		}
		if err := s.storage.Save(*published); err != nil {
			if restore != nil {
				restore()
			}
			return err
		}
		changed := !sameLogin(local, published) || s.state.loaded && !sameLogin(s.state.saved, published)
		if changed {
			if _, err := s.state.nextGeneration(); err != nil {
				return err
			}
			s.state.refresh = nil
		}
		s.state.saved, s.state.loaded = published, true
		outcome = SessionAdopted
		return nil
	})
	if err != nil {
		return SessionUnchanged, err
	}
	return outcome, nil
}

func replaceAnonymousIdentity(directory string, published *AnonymousIdentity, switched bool) (func(), error) {
	files := NewFileSessionStorage(directory, NativeLayout)
	old, err := files.readPrivate(AnonymousAccountFile, maxSessionBytes)
	if err != nil {
		return nil, err
	}
	restore := func() {
		if old == nil {
			_ = files.removePrivate(AnonymousAccountFile)
			return
		}
		_ = files.writePrivate(AnonymousAccountFile, old)
	}
	if published == nil {
		if switched {
			if err := files.removePrivate(AnonymousAccountFile); err != nil {
				return nil, err
			}
		}
		return restore, nil
	}
	data, err := sjson.Marshal(*published)
	if err != nil {
		return nil, Storage
	}
	if err := files.writePrivate(AnonymousAccountFile, data); err != nil {
		return nil, err
	}
	return restore, nil
}

// ReadPublishedIdentity 读取并校验发布方的匿名身份，不创建目录。
func ReadPublishedIdentity(path string) (*AnonymousIdentity, error) {
	parent, ok := pathtrust.Parent(path)
	name, named := pathtrust.FileName(path)
	if !ok || !named {
		return nil, Invalid
	}
	data, err := NewFileSessionStorage(parent, NativeLayout).readPrivateWithTrust(name, maxSessionBytes, true)
	if err != nil || data == nil {
		return nil, err
	}
	var identity AnonymousIdentity
	if sjson.Unmarshal(data, &identity) != nil || !identity.valid() {
		return nil, Storage
	}
	return &identity, nil
}
