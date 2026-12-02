package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
)

func accountGoogleChallengeStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountGoogleChallengeAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "google_challenge" || action.Purpose != "" && action.Purpose != "login" && action.Purpose != "link" || action.Purpose == "link" && action.Target != nil || action.Target != nil && !account.ValidGoogleLoopbackTarget(*action.Target) {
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
		challenge, err = signedIn.LinkGoogleIDTokenChallenge(r.Ctx)
	} else if action.Target == nil {
		challenge, err = signedIn.GoogleIDTokenChallenge(r.Ctx)
	} else {
		challenge, err = signedIn.GoogleLoopbackChallenge(r.Ctx, *action.Target)
	}
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	value := map[string]any{"challengeId": challenge.ChallengeID, "expiresIn": challenge.ExpiresIn, "nonce": challenge.Nonce}
	if challenge.AuthorizationURL != nil {
		value["authorizationUrl"] = *challenge.AuthorizationURL
	}
	return OK(value)
}
