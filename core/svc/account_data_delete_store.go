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
	for _, section := range action.Sections {
		if section == "voice" {
			return accountRust(r, d.Rust)
		}
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	access, err := communityStoreAccessToken(r.Ctx, d.Rust, store, nil)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	if err := api.DataDelete(context.WithoutCancel(r.Ctx), action.Sections, access.AccessToken); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(nil)
}
