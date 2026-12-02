package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
)

func accountAppleWebStartStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountAppleWebStartAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "apple_web_start" || action.Purpose != "" && action.Purpose != "login" && action.Purpose != "link" {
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
	var started account.AppleWebSignIn
	if action.Purpose == "link" {
		started, err = signedIn.LinkAppleWebStart(r.Ctx, action.App)
	} else {
		started, err = signedIn.AppleWebStart(r.Ctx, action.App)
	}
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(map[string]any{"authorizationUrl": started.AuthorizationURL, "expiresIn": started.ExpiresIn, "codeVerifier": started.CodeVerifier})
}
