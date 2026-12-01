package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

func accountProvidersStoreCall(ctx context.Context, d *Deps, raw []byte) []byte {
	var action accountEmptyAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "providers" {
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
	providers, err := api.Providers(ctx)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(account.ProvidersForPage(providers))
}
