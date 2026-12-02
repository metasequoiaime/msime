package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
)

func accountDeleteStoreCall(r *Request, d *Deps, raw []byte, store uint64, detailed bool) []byte {
	var action accountEmptyAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "delete" && action.Operation != "account_delete" {
		return Err(account.Invalid.Code(), nil)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return accountDetailedError(err)
	}
	defer api.Close()
	signedIn, anonymous, backend, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return accountDetailedError(err)
	}
	if detailed {
		if err := signedIn.DeleteAccountDetailed(r.Ctx); err != nil {
			return accountDetailedError(err)
		}
	} else if err := signedIn.DeleteAccount(r.Ctx); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	voiceErr := anonymous.DeleteAnonymousVoiceSamples(r.Ctx, account.AnonymousIdentityInStore(backend))
	return OK(map[string]any{"voice_samples": accountVoiceSamplesResult(voiceErr)})
}
