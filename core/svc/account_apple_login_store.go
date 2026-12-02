package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
)

func accountAppleLoginStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountAppleLoginAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "apple_login" {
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
	user, err := signedIn.SignInApple(r.Ctx, action.ChallengeID, action.IdentityToken)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(account.StatusForPage(&user))
}
