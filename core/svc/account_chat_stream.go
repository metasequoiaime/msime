package svc

import (
	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/text"
	"msime/core/router"
	"msime/core/wire"
)

const accountChatStreamRequestLimit = 1024 * 1024

func init() { addArea("account_chat_stream", accountChatStreamRegister) }

var accountChatStreamRequests = account.NewChatStreamRequests()

type accountChatStreamRequest struct {
	_               serde.Serde           `serde:"AccountChatStreamRequest,deny_unknown_fields"`
	Directory       *string               `serde:"directory,default"`
	LegacyDirectory *string               `serde:"legacy_directory,default"`
	SessionStore    *uint64               `serde:"session_store,default"`
	ClientAgent     *string               `serde:"client_agent,default"`
	RequestID       string                `serde:"request_id"`
	Messages        []account.ChatMessage `serde:"messages"`
	Model           string                `serde:"model"`
}

func accountChatStreamRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:         "account_chat_stream",
		Flags:        FlagJobRequired | FlagCancellable,
		Shape:        wire.ShapeBuf,
		Args:         []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
		CancelTarget: "account_chat_cancel",
		RequestID:    true,
	}, func(r *Request) []byte { return accountChatStream(r, d) })
	Handle(c, Spec{
		Name:  "account_chat_cancel",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return accountChatCancel(r, d) })
}

type accountChatCancelRequest struct {
	_         serde.Serde `serde:"AccountChatCancelRequest,deny_unknown_fields"`
	RequestID string      `serde:"request_id"`
}

func accountChatCancel(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > 4*1024 {
		return Err(account.Invalid.Code(), nil)
	}
	var request accountChatCancelRequest
	if serde.Parse(r.Params, &request) != nil || !text.IsBoundedASCIIIdentifier(request.RequestID, 96) {
		return Err(account.Invalid.Code(), nil)
	}
	if accountChatStreamRequests.Cancel(request.RequestID) {
		return OK(true)
	}
	if d.Rust != nil {
		raw, err := d.Rust.Call(r.Ctx, r.Method, r.Params)
		if err == nil {
			return raw
		}
	}
	return OK(false)
}

func accountChatStream(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > accountChatStreamRequestLimit {
		return Err(account.Invalid.Code(), nil)
	}
	var request accountChatStreamRequest
	if failure := r.Parse(&request); failure != nil {
		return Err(account.Invalid.Code(), nil)
	}
	if !text.IsBoundedASCIIIdentifier(request.RequestID, 96) || request.Directory == nil && request.SessionStore == nil {
		return Err(account.Invalid.Code(), nil)
	}
	if request.ClientAgent != nil && !account.ValidClientAgent(*request.ClientAgent) {
		return Err(account.Invalid.Code(), nil)
	}
	if request.Directory != nil && (len(*request.Directory) > 4096 || !pathtrust.IsAbs(*request.Directory)) {
		return Err(account.Invalid.Code(), nil)
	}
	if request.LegacyDirectory != nil && (len(*request.LegacyDirectory) > 4096 || !pathtrust.IsAbs(*request.LegacyDirectory)) {
		return Err(account.Invalid.Code(), nil)
	}
	if request.SessionStore != nil {
		return accountChatStreamStore(r, d, request)
	}
	directory := *request.Directory
	if request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, directory)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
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
	accountSession := account.NewSession(api, account.NewFileSessionStorage(directory, account.NativeLayout))
	anonymousSession := account.NewSession(api, account.NewAnonymousSessionStorage(directory))
	streamCtx, finish, err := accountChatStreamRequests.Begin(r.Ctx, request.RequestID)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer finish()
	access, err := account.SharedAccessTokenIn(streamCtx, accountSession, anonymousSession, nil, nil)
	if err == account.Unauthorized {
		if ensureErr := account.EnsureAnonymousAccountWith(streamCtx, api, directory); ensureErr != nil {
			return Err(accountAccessTokenError(ensureErr), nil)
		}
		access, err = account.SharedAccessTokenIn(streamCtx, accountSession, anonymousSession, nil, nil)
	}
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	var deltas func(string)
	if r.Job != nil {
		deltas = r.Job.Delta
	}
	reply, err := api.ChatStreamDetailed(streamCtx, request.Messages, request.Model, access.AccessToken, deltas)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(reply)
}

func accountChatStreamStore(r *Request, d *Deps, request accountChatStreamRequest) []byte {
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	streamCtx, finish, err := accountChatStreamRequests.Begin(r.Ctx, request.RequestID)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer finish()
	signedIn, anonymous, backend, err := newHostSessionPairWithAPI(streamCtx, d, *request.SessionStore, api)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	access, err := account.SharedAccessTokenIn(streamCtx, signedIn, anonymous, nil, nil)
	if err == account.Unauthorized {
		if ensureErr := account.EnsureAnonymousAccountIn(streamCtx, anonymous, backend); ensureErr != nil {
			return Err(accountAccessTokenError(ensureErr), nil)
		}
		access, err = account.SharedAccessTokenIn(streamCtx, signedIn, anonymous, nil, nil)
	}
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	var deltas func(string)
	if r.Job != nil {
		deltas = r.Job.Delta
	}
	reply, err := api.ChatStreamDetailed(streamCtx, request.Messages, request.Model, access.AccessToken, deltas)
	if failure, ok := err.(account.Failure); ok && failure.IsUnauthorized() {
		replacement, replacementErr := account.SharedAccessTokenIn(streamCtx, signedIn, anonymous, &access.AccessToken, nil)
		if replacementErr != nil {
			return Err(accountAccessTokenError(replacementErr), nil)
		}
		if replacement.UserID != access.UserID {
			return Err(account.Cancelled.Code(), nil)
		}
		reply, err = api.ChatStreamDetailed(streamCtx, request.Messages, request.Model, replacement.AccessToken, deltas)
	}
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(reply)
}

func accountChatStreamRust(r *Request, rust router.Caller) []byte {
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	raw, err := rust.Call(r.Ctx, r.Method, r.Params)
	if err != nil {
		return Err(account.Unavailable.Code(), nil)
	}
	return raw
}
