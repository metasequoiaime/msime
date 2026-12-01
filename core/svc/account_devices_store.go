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
	devices, err := api.Devices(ctx, access.AccessToken)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(devices)
}
