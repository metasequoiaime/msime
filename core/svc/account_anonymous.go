package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

func accountAnonymousCall(r *Request, d *Deps, request accountRequest, operation string) []byte {
	var action accountEmptyAction
	if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation {
		return Err(account.Invalid.Code(), nil)
	}

	directory := *request.Directory
	// 保留 Rust 账号入口的顺序：删除前接管登录会话，注册直接进入匿名流程。
	if operation == "voice_delete" && request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, directory)
	}
	api, err := newAccountClient(d.Network, request.ClientAgent)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	if operation == "ensure_anonymous" {
		if err := account.EnsureAnonymousAccountWith(r.Ctx, api, directory); err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(true)
	}
	anonymous := account.NewSession(api, account.NewAnonymousSessionStorage(directory))
	if err := anonymous.DeleteAnonymousVoiceSamples(r.Ctx, account.AnonymousIdentityInDirectory(directory)); err != nil {
		return accountDetailedError(err)
	}
	return OK(nil)
}

func accountVoiceDeleteWithoutNetwork(directory string) []byte {
	identity, err := account.AnonymousIdentityInDirectory(directory).Saved()
	if err != nil {
		return accountDetailedError(err)
	}
	if identity == nil {
		return OK(nil)
	}
	return Err(account.Unavailable.Code(), nil)
}

func accountEnsureAnonymousWithoutNetwork(directory string) []byte {
	saved, err := account.NewAnonymousSessionStorage(directory).Load()
	if err != nil {
		return accountDetailedError(err)
	}
	if saved != nil {
		return OK(true)
	}
	return Err(account.Unavailable.Code(), nil)
}

func accountLogoutWithoutNetwork(ctx context.Context, directory string) []byte {
	session := account.NewSession(nil, account.NewFileSessionStorage(directory, account.NativeLayout))
	if err := session.Forget(ctx); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return Err(account.Unavailable.Code(), nil)
}
