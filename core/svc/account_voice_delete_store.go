package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
)

func accountVoiceDeleteStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountEmptyAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "voice_delete" {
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
	_, anonymous, backend, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return accountDetailedError(err)
	}
	if err := anonymous.DeleteAnonymousVoiceSamples(r.Ctx, account.AnonymousIdentityInStore(backend)); err != nil {
		return accountDetailedError(err)
	}
	return OK(nil)
}
