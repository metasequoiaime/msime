package account

import (
	"context"
	"crypto/rand"
	"math/big"
	"strings"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const (
	AnonymousAccountFile = "anonymous-account.json"
	AnonymousSessionFile = "anonymous-session.json"
)

type AnonymousIdentity struct {
	_       serde.Serde `serde:"AnonymousIdentity"`
	Subject string      `serde:"subject" json:"subject"`
	Secret  string      `serde:"secret" json:"secret"`
}

func (identity AnonymousIdentity) valid() bool {
	suffix, ok := strings.CutPrefix(identity.Subject, "msime-")
	return ok && len(suffix) == 16 && lowerAlphaNumeric(suffix) && len(identity.Secret) == 48 && lowerAlphaNumeric(identity.Secret)
}

func newAnonymousIdentity() (AnonymousIdentity, error) {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	var characters [64]byte
	limit := big.NewInt(int64(len(alphabet)))
	for i := range characters {
		index, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return AnonymousIdentity{}, Unavailable
		}
		characters[i] = alphabet[index.Int64()]
	}
	return AnonymousIdentity{Subject: "msime-" + string(characters[:16]), Secret: string(characters[16:])}, nil
}

// AnonymousIdentitySource 的两个构造入口对应原目录模式与宿主安全存储模式，读取不会隐式注册新账号。
type AnonymousIdentitySource struct {
	directory string
	backend   SessionStoreBackend
}

func AnonymousIdentityInDirectory(directory string) AnonymousIdentitySource {
	return AnonymousIdentitySource{directory: directory}
}

func AnonymousIdentityInStore(backend SessionStoreBackend) AnonymousIdentitySource {
	return AnonymousIdentitySource{backend: backend}
}

func (source AnonymousIdentitySource) Saved() (*AnonymousIdentity, error) {
	var data []byte
	var err error
	if source.backend != nil {
		data, err = source.backend.Read(StoreAnonymousIdentity, StoreAnonymousIdentity.Capacity())
	} else {
		data, err = NewFileSessionStorage(source.directory, NativeLayout).readPrivate(AnonymousAccountFile, maxSessionBytes)
	}
	if err != nil || data == nil {
		return nil, err
	}
	var identity AnonymousIdentity
	if len(data) > maxSessionBytes || serde.Parse(data, &identity) != nil || !identity.valid() {
		return nil, Storage
	}
	return &identity, nil
}

func (source AnonymousIdentitySource) HasSaved() (bool, error) {
	identity, err := source.Saved()
	return identity != nil, err
}

// Ensure 只在没有身份时生成并发布；并发发布失败后采用赢家，已有坏文档保持原样。
func (source AnonymousIdentitySource) Ensure() (AnonymousIdentity, error) {
	if saved, err := source.Saved(); err != nil {
		return AnonymousIdentity{}, err
	} else if saved != nil {
		return *saved, nil
	}
	identity, err := newAnonymousIdentity()
	if err != nil {
		return AnonymousIdentity{}, err
	}
	data, err := sjson.Marshal(identity)
	if err != nil {
		return AnonymousIdentity{}, Storage
	}
	outcome, err := source.publish(data)
	if err != nil {
		return AnonymousIdentity{}, err
	}
	if outcome == Written {
		return identity, nil
	}
	saved, err := source.Saved()
	if err != nil {
		return AnonymousIdentity{}, err
	}
	if saved == nil {
		return AnonymousIdentity{}, Storage
	}
	return *saved, nil
}

func (source AnonymousIdentitySource) publish(data []byte) (WriteOutcome, error) {
	if source.backend != nil {
		return source.backend.Write(StoreAnonymousIdentity, data)
	}
	files := NewFileSessionStorage(source.directory, NativeLayout)
	if err := files.createDirectory(); err != nil {
		return Written, err
	}
	directory, err := storage.OpenPrivateDirectory(source.directory)
	if err != nil {
		return Written, Storage
	}
	defer directory.Close()
	written, err := directory.WriteFileNoClobber(AnonymousAccountFile, data)
	if err != nil {
		return Written, Storage
	}
	if !written {
		return AlreadyExists, nil
	}
	return Written, nil
}

// AnonymousSessionStorage 的文档保持 Native 格式，刷新与登录会话共用 account-refresh.lock。
type AnonymousSessionStorage struct{ files *FileSessionStorage }

func NewAnonymousSessionStorage(directory string) *AnonymousSessionStorage {
	return &AnonymousSessionStorage{NewFileSessionStorage(directory, NativeLayout)}
}

func (s *AnonymousSessionStorage) Load() (*SavedSession, error) {
	data, err := s.files.readPrivate(AnonymousSessionFile, maxSessionBytes)
	if err != nil || data == nil {
		return nil, err
	}
	// 原匿名文件直接反序列化结构体，与登录文件的多布局、Value 重复键规则不同。
	var wire nativeSessionWire
	if serde.Parse(data, &wire) != nil {
		return nil, Storage
	}
	id, err := storedUUID(wire.SessionID)
	if err != nil {
		return nil, err
	}
	return &SavedSession{Tokens: wire.Tokens, ExpiresAtUnixMS: wire.ExpiresAtUnixMS, SessionID: id}, nil
}

func (s *AnonymousSessionStorage) Save(saved SavedSession) error {
	data, err := encodeSession(NativeLayout, saved)
	if err != nil {
		return err
	}
	return s.files.writePrivate(AnonymousSessionFile, data)
}

func (s *AnonymousSessionStorage) Clear() error {
	if storage.RejectSymlink(s.files.Directory()) != nil {
		return Storage
	}
	return s.files.removePrivate(AnonymousSessionFile)
}

func (s *AnonymousSessionStorage) LoadClipboardKeystore() (*string, error) { return nil, Storage }
func (s *AnonymousSessionStorage) SaveClipboardKeystore(string) error      { return Storage }
func (s *AnonymousSessionStorage) SharedAcrossProcesses() bool             { return true }
func (s *AnonymousSessionStorage) WithRefreshLock(ctx context.Context, body func() error) error {
	return s.files.WithRefreshLock(ctx, body)
}

func (s *Session) signInAnonymous(ctx context.Context, identity AnonymousIdentity, stillCurrent func() (bool, error)) error {
	challenge, err := s.RequestCode(ctx, "anonymous", identity.Subject)
	if err != nil {
		return err
	}
	_, err = s.signInExchanging(ctx, func() (Tokens, error) { return s.api.Login(ctx, challenge.ChallengeID, identity.Secret) }, stillCurrent, nil)
	return err
}

func (s *Session) signInAnonymousDetailed(ctx context.Context, identity AnonymousIdentity, stillCurrent func() (bool, error)) error {
	challenge, err := s.api.ChallengeDetailed(ctx, "anonymous", identity.Subject)
	if err != nil {
		return err
	}
	_, err = s.signInExchanging(ctx, func() (Tokens, error) {
		return s.api.LoginDetailed(ctx, challenge.ChallengeID, identity.Secret)
	}, stillCurrent, nil)
	return err
}

func hasAnonymousSession(store SessionStorage) bool {
	saved, err := store.Load()
	return err == nil && saved != nil && validateSavedSession(*saved) == nil
}

func EnsureAnonymousAccountWith(ctx context.Context, api *BackendClient, directory string) error {
	store := NewAnonymousSessionStorage(directory)
	if err := store.files.createDirectory(); err != nil {
		return err
	}
	if hasAnonymousSession(store) {
		return nil
	}
	source := AnonymousIdentityInDirectory(directory)
	identity, err := source.Ensure()
	if err != nil {
		return err
	}
	err = NewSession(api, store).signInAnonymous(ctx, identity, func() (bool, error) {
		saved, err := source.Saved()
		return err == nil && saved != nil && saved.Subject == identity.Subject && saved.Secret == identity.Secret, nil
	})
	if err == Cancelled && hasAnonymousSession(store) {
		return nil
	}
	return err
}

func EnsureAnonymousAccountIn(ctx context.Context, session *Session, backend SessionStoreBackend) error {
	if hasAnonymousSession(session.storage) {
		return nil
	}
	identity, err := AnonymousIdentityInStore(backend).Ensure()
	if err != nil {
		return err
	}
	return session.signInAnonymous(ctx, identity, nil)
}
