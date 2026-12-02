package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

func accountSessionRevokeStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountSessionRevokeAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "session_revoke" || !account.ValidDeviceSessionID(action.ID) {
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
	signedIn, anonymous, _, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	access, err := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	devices, err := api.Devices(r.Ctx, access.AccessToken)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	for _, device := range devices.Sessions {
		if device.ID == action.ID && device.Current {
			if err := signedIn.Forget(r.Ctx); err != nil {
				return Err(accountAccessTokenError(err), nil)
			}
			return OK(map[string]bool{"signed_out": true})
		}
	}
	if err := api.RevokeDevice(context.WithoutCancel(r.Ctx), action.ID, access.AccessToken); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(map[string]bool{"signed_out": false})
}
