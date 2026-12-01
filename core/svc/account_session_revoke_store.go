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
		return accountRust(r, d.Rust)
	}
	access, err := communityStoreAccessToken(r.Ctx, d.Rust, store, nil)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	devices, err := api.Devices(r.Ctx, access.AccessToken)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	for _, device := range devices.Sessions {
		if device.ID == action.ID && device.Current {
			return accountRust(r, d.Rust)
		}
	}
	if err := api.RevokeDevice(context.WithoutCancel(r.Ctx), action.ID, access.AccessToken); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(map[string]bool{"signed_out": false})
}
