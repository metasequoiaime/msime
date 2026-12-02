package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
)

func accountAppleWebLoginStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountAppleWebLoginAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "apple_web_login" || action.Purpose != "" && action.Purpose != "login" && action.Purpose != "link" || !account.ValidAppleWebLogin(action.Grant, action.CodeVerifier) {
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
	var user account.User
	if action.Purpose == "link" {
		user, err = signedIn.LinkAppleWeb(r.Ctx, action.Grant, action.CodeVerifier)
	} else {
		user, err = signedIn.SignInAppleWeb(r.Ctx, action.Grant, action.CodeVerifier)
	}
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(account.StatusForPage(&user))
}
