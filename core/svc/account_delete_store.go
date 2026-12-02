package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
)

func accountDeleteStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountEmptyAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "account_delete" {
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
	if err := signedIn.DeleteAccountDetailed(r.Ctx); err != nil {
		return accountDetailedError(err)
	}
	voiceErr := anonymous.DeleteAnonymousVoiceSamples(r.Ctx, account.AnonymousIdentityInStore(backend))
	return OK(map[string]any{"voice_samples": accountVoiceSamplesResult(voiceErr)})
}
