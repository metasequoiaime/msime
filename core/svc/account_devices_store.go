package svc

import (
	"context"

	"msime/core/account"
)

func accountSessionsListStoreCall(ctx context.Context, d *Deps, raw []byte, store uint64) []byte {
	if !accountDevicesActionValid("sessions_list", raw) {
		return Err(account.Invalid.Code(), nil)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	access, err := communityStoreAccessToken(ctx, d.Rust, store, nil)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	devices, err := api.Devices(ctx, access.AccessToken)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(devices)
}
