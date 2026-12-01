package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

func accountPhrasesStoreCall(ctx context.Context, d *Deps, raw []byte, store uint64) []byte {
	var probe struct {
		Operation string `json:"operation"`
	}
	if sjson.Unmarshal(raw, &probe) != nil || !accountPhrasesActionValid(probe.Operation, raw) {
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
	if probe.Operation == "phrases_load" {
		value, err := api.Phrases(ctx, access.AccessToken)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		return OK(value)
	}
	var action accountPhrasesSaveAction
	if sjson.Unmarshal(raw, &action) != nil {
		return Err(account.Invalid.Code(), nil)
	}
	value, err := api.PutPhrases(ctx, account.Phrases{Revision: action.Revision, Phrases: *action.Phrases}, access.AccessToken)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(value)
}
