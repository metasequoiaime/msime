package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/serde"
)

func accountDiagnosticsStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	if err := accountValidateDiagnosticsManagement(raw); err != nil {
		return Err(account.Invalid.Code(), nil)
	}
	var action accountDiagnosticsManagementAction
	_ = serde.Parse(raw, &action)
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return accountDetailedError(err)
	}
	defer api.Close()
	signedIn, anonymous, _, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return accountDetailedError(err)
	}
	access, err := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
	if err != nil {
		return accountDetailedError(err)
	}
	if action.UserID != access.UserID {
		return Err(account.Cancelled.Code(), nil)
	}
	var value any
	switch action.Operation {
	case "diagnostics_state":
		value, err = api.DiagnosticsState(r.Ctx, access.AccessToken)
	case "diagnostics_regenerate_token":
		var token string
		token, err = api.DiagnosticsRegenerateToken(context.WithoutCancel(r.Ctx), access.AccessToken)
		value = map[string]string{"token": token}
	case "diagnostics_delete":
		err = api.DiagnosticsDelete(r.Ctx, access.AccessToken)
	default:
		return Err(account.Invalid.Code(), nil)
	}
	if err != nil {
		return accountDetailedError(err)
	}
	return OK(value)
}
