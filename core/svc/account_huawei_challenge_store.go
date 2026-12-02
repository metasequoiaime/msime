package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
)

func accountHuaweiChallengeStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountEmptyAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "huawei_challenge" {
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
	challenge, err := signedIn.HuaweiChallenge(r.Ctx)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(map[string]any{"challengeId": challenge.ChallengeID, "expiresIn": challenge.ExpiresIn, "nonce": challenge.Nonce})
}
