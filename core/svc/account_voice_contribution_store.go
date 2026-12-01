package svc

import (
	"context"

	"msime/core/account"
)

func accountVoiceContributionStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	contribution, err := accountPreparedVoiceContribution(raw)
	if err != nil {
		return accountDetailedError(err)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return accountDetailedError(err)
	}
	defer api.Close()
	signedIn, anonymous, _, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return accountDetailedError(err)
	}
	access, err := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
	if err != nil {
		return accountDetailedError(err)
	}
	result, err := api.SubmitVoiceContributionWithToken(context.WithoutCancel(r.Ctx), contribution, access.AccessToken)
	if err != nil {
		return accountDetailedError(err)
	}
	return OK(result)
}
