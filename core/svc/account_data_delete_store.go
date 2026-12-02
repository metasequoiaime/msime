package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

func accountDataDeleteStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountDataDeleteAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "data_delete" || !account.ValidDataSections(action.Sections) {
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
	signedIn, anonymous, backend, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	access, err := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	if err := api.DataDelete(context.WithoutCancel(r.Ctx), action.Sections, access.AccessToken); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	if containsDataSection(action.Sections, "voice") {
		voiceErr := anonymous.DeleteAnonymousVoiceSamples(r.Ctx, account.AnonymousIdentityInStore(backend))
		return OK(map[string]any{"voice_samples": accountVoiceSamplesResult(voiceErr)})
	}
	return OK(nil)
}
