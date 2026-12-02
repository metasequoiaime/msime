package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
)

func accountRequestCodeStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountRequestCodeAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "request_code" || action.Purpose != "" && action.Purpose != "login" && action.Purpose != "link" || action.Purpose == "link" && action.Provider != "email" || !account.ValidRequestCode(action.Provider, action.Target) {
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
	var challenge account.Challenge
	if action.Purpose == "link" {
		challenge, err = signedIn.LinkRequestCode(r.Ctx, action.Provider, action.Target)
	} else {
		challenge, err = signedIn.RequestCodeDetailed(r.Ctx, action.Provider, action.Target)
	}
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(account.ChallengeForPage(challenge))
}
