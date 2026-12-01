package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

func accountRenameStoreCall(ctx context.Context, d *Deps, raw []byte, store uint64) []byte {
	var action accountRenameAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "rename" {
		return Err(account.Invalid.Code(), nil)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	signedIn, anonymous, _, err := newHostSessionPairWithAPI(ctx, d, store, api)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	access, err := account.SharedAccessTokenIn(ctx, signedIn, anonymous, nil, nil)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	if err := api.Rename(ctx, action.DisplayName, access.AccessToken); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	profile, err := api.Profile(ctx, access.AccessToken)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(account.ProfileForPage(profile))
}
