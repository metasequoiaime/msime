package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
)

func accountHuaweiLoginStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountHuaweiLoginAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "huawei_login" {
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
	signedIn, _, _, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	user, err := signedIn.SignInHuaweiIDToken(r.Ctx, action.ChallengeID, action.IDToken)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(account.StatusForPage(&user))
}
