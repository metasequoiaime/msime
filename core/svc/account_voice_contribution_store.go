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
	access, err := communityStoreAccessToken(r.Ctx, d.Rust, store, nil)
	if err != nil {
		return accountDetailedError(err)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return accountDetailedError(err)
	}
	defer api.Close()
	result, err := api.SubmitVoiceContributionWithToken(context.WithoutCancel(r.Ctx), contribution, access.AccessToken)
	if err != nil {
		return accountDetailedError(err)
	}
	return OK(result)
}
