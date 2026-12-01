package svc

import "msime/core/account"

func accountPreferencesPutStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	value, userID, err := parseAccountPreferencesPutAction(raw)
	if err != nil {
		if err == account.Invalid {
			return Err(account.Invalid.Code(), nil)
		}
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
		return Err(accountAccessTokenError(err), nil)
	}
	if userID != nil && *userID != access.UserID {
		return Err(account.Cancelled.Code(), nil)
	}
	saved, err := api.PutPreferencesDetailed(r.Ctx, value, access.AccessToken)
	if err != nil {
		return accountDetailedError(err)
	}
	return OK(saved)
}
