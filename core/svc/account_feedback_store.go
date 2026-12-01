package svc

import (
	"context"

	"msime/core/account"
)

func accountFeedbackStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	feedback, err := accountPreparedFeedback(raw)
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
	receipt, err := api.SendFeedback(context.WithoutCancel(r.Ctx), feedback, access.AccessToken)
	if err != nil {
		return accountDetailedError(err)
	}
	return OK(receipt)
}
