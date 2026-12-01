package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

func accountQqStoreCall(ctx context.Context, d *Deps, raw []byte, store uint64, operation string) []byte {
	if !accountQqActionValid(operation, raw) {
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
	switch operation {
	case "qq_links":
		value, err := api.QQLinks(ctx, access.AccessToken)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(value)
	case "qq_link_redeem":
		var action accountQqLinkRedeemAction
		if sjson.Unmarshal(raw, &action) != nil {
			return Err(account.Invalid.Code(), nil)
		}
		value, err := api.RedeemQqLink(ctx, account.NormalizeQqLinkCode(action.Code), access.AccessToken)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(value)
	case "qq_link_delete":
		var action accountQqLinkDeleteAction
		if sjson.Unmarshal(raw, &action) != nil {
			return Err(account.Invalid.Code(), nil)
		}
		if err := api.DeleteQqLink(ctx, action.ID, access.AccessToken); err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(nil)
	default:
		return Err(account.Invalid.Code(), nil)
	}
}
