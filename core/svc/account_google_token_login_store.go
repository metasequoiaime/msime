package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
)

func accountGoogleTokenLoginStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountGoogleTokenLoginAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "google_token_login" || action.Purpose != "" && action.Purpose != "login" && action.Purpose != "link" {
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
		user, err = signedIn.LinkGoogleIDToken(r.Ctx, action.ChallengeID, action.IDToken)
	} else {
		user, err = signedIn.SignInGoogleIDToken(r.Ctx, action.ChallengeID, action.IDToken)
	}
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(account.StatusForPage(&user))
}
