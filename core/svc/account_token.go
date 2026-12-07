package svc

import (
	"errors"
	"unicode/utf8"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/wire"
)

const (
	accountAccessTokenRequestLimit = 16 * 1024
	accountDirectoryRequestLimit   = 4096
)

func init() { addArea("account_token", accountAccessTokenRegister) }

// accountAccessTokenRegister 注册桌面输入法取共享账号令牌的入口。移动端使用 Rust 的宿主注入存储，路由表不会把本入口用于移动端。
func accountAccessTokenRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "ensure_anonymous_account",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "directory", Enc: wire.EncText}},
	}, func(r *Request) []byte { return ensureAnonymousAccount(r, d) })
	Handle(c, Spec{
		Name:  "ensure_anonymous_account_with_agent",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return ensureAnonymousAccountWithAgent(r, d) })
	Handle(c, Spec{
		Name:  "account_access_token",
		Flags: FlagAcceptsStore,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return accountAccessToken(r, d) })
}

func ensureAnonymousAccount(r *Request, d *Deps) []byte {
	var directory string
	if failure := r.Parse(&directory); failure != nil {
		return failure
	}
	if len(directory) > accountDirectoryRequestLimit {
		return Err("invalid account directory buffer", nil)
	}
	if !pathtrust.IsAbs(directory) {
		return Err("account directory must be absolute", nil)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Error(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(err.Error(), nil)
	}
	defer api.Close()
	if err := account.EnsureAnonymousAccountWith(r.Ctx, api, directory); err != nil {
		return Err(err.Error(), nil)
	}
	return OK(true)
}

func ensureAnonymousAccountWithAgent(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > 32*1024 {
		return Err("account_invalid", nil)
	}
	var request struct {
		_           Serde   `serde:"EnsureAnonymousRequest,deny_unknown_fields"`
		Directory   string  `serde:"directory"`
		ClientAgent *string `serde:"client_agent,default"`
	}
	if failure := r.Parse(&request); failure != nil || len(request.Directory) > accountDirectoryRequestLimit || !pathtrust.IsAbs(request.Directory) {
		return Err("account_invalid", nil)
	}
	if request.ClientAgent != nil && !account.ValidClientAgent(*request.ClientAgent) {
		return Err("account_invalid", nil)
	}
	if d.Network == nil {
		return Err("account_unavailable", nil)
	}
	var api *account.BackendClient
	var err error
	if request.ClientAgent == nil {
		api, err = account.NewClient(d.Network)
	} else {
		api, err = account.NewClientWithUserAgent(d.Network, *request.ClientAgent)
	}
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	if err := account.EnsureAnonymousAccountWith(r.Ctx, api, request.Directory); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(true)
}

type accountAccessTokenRequest struct {
	_             Serde   `serde:"AccountAccessTokenRequest,deny_unknown_fields"`
	Directory     *string `serde:"directory,default"`
	SessionStore  *uint64 `serde:"session_store,default"`
	RejectedToken *string `serde:"rejected_token,default"`
}

func accountAccessToken(r *Request, d *Deps) []byte {
	if len(r.Params) > accountAccessTokenRequestLimit {
		return Err("account_invalid", nil)
	}
	var request accountAccessTokenRequest
	if failure := r.Parse(&request); failure != nil || (request.Directory == nil) == (request.SessionStore == nil) {
		return Err("account_invalid", nil)
	}
	if request.Directory != nil {
		directory := *request.Directory
		if len(directory) > accountAccessTokenRequestLimit || !utf8.ValidString(directory) || !pathtrust.IsAbs(directory) {
			return Err("account_invalid", nil)
		}
	}
	if d.Network == nil {
		return Err("account_unavailable", nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	var accountSession, anonymousSession *account.Session
	if request.SessionStore != nil {
		backend, locks, err := newSessionStoreBackend(r.Ctx, sessionStoreEngineFor(d), *request.SessionStore)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		storage := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
		anonymousStorage := account.NewHostSessionStorage(backend, account.AnonymousSlot, locks)
		accountSession = account.NewSession(api, storage)
		anonymousSession = account.NewSession(api, anonymousStorage)
	} else {
		directory := *request.Directory
		accountSession = account.NewSession(api, account.NewFileSessionStorage(directory, account.NativeLayout))
		anonymousSession = account.NewSession(api, account.NewAnonymousSessionStorage(directory))
	}
	token, err := account.SharedAccessTokenIn(r.Ctx, accountSession, anonymousSession, request.RejectedToken, nil)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(token)
}

func accountAccessTokenError(err error) string {
	var failure account.Failure
	if errors.As(err, &failure) {
		return failure.Code()
	}
	var classified account.Error
	if errors.As(err, &classified) {
		return classified.Code()
	}
	return account.Unavailable.Code()
}
