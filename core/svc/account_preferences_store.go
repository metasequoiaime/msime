package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

func accountPreferencesStoreCall(ctx context.Context, d *Deps, raw []byte, store uint64, schema bool) []byte {
	var action accountEmptyAction
	if sjson.Unmarshal(raw, &action) != nil || (schema && action.Operation != "preferences_schema") || !schema && action.Operation != "preferences_load" {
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
	signedIn, anonymous, _, err := newHostSessionPairWithAPI(ctx, d, store, api)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	access, err := account.SharedAccessTokenIn(ctx, signedIn, anonymous, nil, nil)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	if schema {
		value, err := api.PreferenceSchema(ctx, access.AccessToken)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(account.PreferenceSchemaForPage(value))
	}
	value, err := api.Preferences(ctx, access.AccessToken)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(value)
}
